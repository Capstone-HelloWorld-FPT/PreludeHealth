package auth

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/verificationcode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/ratelimit"
	"preludehealth/backend/internal/platform/rest"
)

const (
	passwordLinkTTL = 24 * time.Hour

	// purposeActivation marks the link that sets the first password of an account the clinic created, and
	// purposePasswordLink one that replaces a password.
	purposeActivation   = "account_activation"
	purposePasswordLink = "password_link"
)

// IsUnusedActivation is there for as long as the owner of an account the clinic made has set no password.
var IsUnusedActivation = verificationcode.And(
	verificationcode.PurposeEQ(purposeActivation), verificationcode.ConsumedAtIsNil(),
)

func IsAwaitingActivation(ctx context.Context, db *ent.Client, accountID int64) (bool, error) {
	return db.VerificationCode.Query().Where(verificationcode.AccountIDEQ(accountID), IsUnusedActivation).Exist(ctx)
}

// PasswordLinks makes accounts for other people and emails their owners a link to set the password or change the email.
type PasswordLinks struct {
	DB      *ent.Client
	Limiter *ratelimit.Limiter
	Mailer  *mailer.Sender
	WebURL  string
}

type NewAccount struct {
	FirstName     string
	MiddleName    string
	LastName      string
	Email         string
	DateOfBirth   *time.Time
	BiologicalSex *account.BiologicalSex
}

// Create makes an account nobody can sign in to until its owner sets a password. Call SendFirst at the end of the same
// transaction.
func (l *PasswordLinks) Create(ctx context.Context, tx *ent.Client, by *ent.Account, who NewAccount) (*ent.Account, error) {
	_, unknownPassword, err := authn.GenerateOpaqueToken()
	if err != nil {
		return nil, err
	}
	hashed, err := authn.HashPassword(unknownPassword)
	if err != nil {
		return nil, err
	}
	create := tx.Account.Create().SetFirstName(strings.TrimSpace(who.FirstName)).SetLastName(strings.TrimSpace(who.LastName)).
		SetEmail(strings.ToLower(strings.TrimSpace(who.Email))).SetPassword(hashed).
		SetNillableDateOfBirth(who.DateOfBirth).SetNillableBiologicalSex(who.BiologicalSex)
	if middle := strings.TrimSpace(who.MiddleName); middle != "" {
		create.SetMiddleName(middle)
	}
	created, err := create.Save(ctx)
	if err != nil {
		return nil, err
	}
	return created, audit.By(by.ID, "account.created").On("account", created.ID).Record(ctx, tx)
}

// SendFirst emails last, so a failed email undoes the caller's transaction.
func (l *PasswordLinks) SendFirst(ctx context.Context, tx *ent.Client, to *ent.Account, asksForTerms bool) error {
	return l.send(ctx, tx, to, purposeActivation, asksForTerms)
}

// Resend emails a new link and ends the earlier ones. It goes only to the account's own address, so whoever asks for it
// can't take over the account.
func (l *PasswordLinks) Resend(ctx context.Context, by *ent.Account, accountID int64, asksForTerms bool) error {
	if !l.Limiter.Allow(fmt.Sprintf("password-link:%d", accountID), 1, time.Minute) {
		return huma.Error429TooManyRequests("Vừa gửi email cho người này. Hãy chờ một phút rồi gửi lại.")
	}
	return db.WithTx(ctx, l.DB, func(tx *ent.Tx) error {
		to, err := tx.Account.Query().Where(account.IDEQ(accountID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		if to.Status == account.StatusSuspended {
			return rest.Refuse("suspended", "Tài khoản này đang bị khóa.")
		}
		isFirst, err := IsAwaitingActivation(ctx, tx.Client(), to.ID)
		if err != nil {
			return err
		}
		purpose, action := purposePasswordLink, "account.password_link_sent"
		if isFirst {
			purpose, action = purposeActivation, "account.activation_sent"
		}
		_, err = tx.VerificationCode.Delete().Where(verificationcode.AccountIDEQ(to.ID),
			verificationcode.PurposeEQ(purpose), verificationcode.ConsumedAtIsNil()).Exec(ctx)
		if err != nil {
			return err
		}
		if err := audit.By(by.ID, action).On("account", to.ID).Record(ctx, tx.Client()); err != nil {
			return err
		}
		return l.send(ctx, tx.Client(), to, purpose, asksForTerms)
	})
}

func (l *PasswordLinks) send(ctx context.Context, tx *ent.Client, to *ent.Account, purpose string, asksForTerms bool) error {
	path, subject := "/activate", "Kích hoạt tài khoản"
	text := "Phòng khám đã tạo tài khoản cho bạn. Mở đường dẫn này để đặt mật khẩu:"
	switch {
	case purpose == purposePasswordLink:
		path, subject = "/activate?for=reset", "Đặt lại mật khẩu"
		text = "Phòng khám gửi cho bạn đường dẫn để đặt lại mật khẩu:"
	case asksForTerms:
		path = "/activate?for=patient"
	}
	code := tx.VerificationCode.Create().SetAccountID(to.ID).SetPurpose(purpose)
	return l.mailLink(ctx, code, to.Email, path, subject, text)
}

// mailLink saves the code and emails the link that uses it up.
func (l *PasswordLinks) mailLink(ctx context.Context, code *ent.VerificationCodeCreate, email, path, subject, text string) error {
	if l.WebURL == "" {
		return rest.NotConnected("máy chủ chưa có địa chỉ trang web (WEB_URL) để gửi đường dẫn")
	}
	token, hash, err := authn.GenerateOpaqueToken()
	if err != nil {
		return err
	}
	saved, err := code.SetCodeHash(hash).SetExpiresAt(time.Now().Add(passwordLinkTTL)).Save(ctx)
	if err != nil {
		return err
	}
	// After "#", so the token never reaches a server's log.
	link := strings.TrimSuffix(l.WebURL, "/") + path + "#" + token
	err = l.Mailer.Send(ctx, mailer.Message{
		To: email, Subject: subject,
		Text: fmt.Sprintf("%s\n\n%s\n\nĐường dẫn dùng được một lần, trong %d giờ. Nếu bạn không liên quan đến việc này, "+
			"hãy bỏ qua email.", text, link, int(passwordLinkTTL.Hours())),
	})
	if err != nil {
		slog.ErrorContext(ctx, "link email failed", "account_id", saved.AccountID, "err", err)
		return huma.Error502BadGateway("Không gửi được email nên chưa lưu gì. Hãy thử lại.")
	}
	return nil
}
