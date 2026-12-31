package auth

import (
	"context"
	"errors"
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
	"preludehealth/backend/internal/platform/rest"
)

const purposeEmailChange = "email_change"

func errEmailTaken() error {
	return rest.Invalid("email", "Email này đã có tài khoản.")
}

// ChangeEmail emails a link to the new address. The email changes once its owner opens the link and enters their
// password, so neither a typo nor whoever asks for the change can take over the account. An account that waits for its
// first password has nobody to protect yet: it gets the email now, with a new activation link.
func (l *PasswordLinks) ChangeEmail(ctx context.Context, by *ent.Account, accountID int64, email string, asksForTerms bool) error {
	email = strings.ToLower(strings.TrimSpace(email))
	var warned string
	err := db.WithTx(ctx, l.DB, func(tx *ent.Tx) error {
		owner, err := tx.Account.Query().Where(account.IDEQ(accountID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		if owner.Status == account.StatusSuspended {
			return rest.Refuse("suspended", "Tài khoản này đang bị khóa.")
		}
		if owner.Email == email {
			return rest.Invalid("email", "Tài khoản đang dùng email này.")
		}
		isTaken, err := tx.Account.Query().Where(account.EmailEQ(email)).Exist(ctx)
		if err != nil {
			return err
		}
		if isTaken {
			return errEmailTaken()
		}
		isAwaiting, err := IsAwaitingActivation(ctx, tx.Client(), owner.ID)
		if err != nil {
			return err
		}
		if !l.Limiter.Allow(fmt.Sprintf("email-change-link:%d", owner.ID), 1, time.Minute) {
			return huma.Error429TooManyRequests("Vừa gửi email cho người này. Hãy chờ một phút rồi gửi lại.")
		}
		_, err = tx.VerificationCode.Delete().Where(verificationcode.AccountIDEQ(owner.ID),
			verificationcode.PurposeIn(purposeEmailChange, purposeActivation), verificationcode.ConsumedAtIsNil()).Exec(ctx)
		if err != nil {
			return err
		}
		if isAwaiting {
			if owner, err = owner.Update().SetEmail(email).Save(ctx); err != nil {
				if ent.IsConstraintError(err) {
					return errEmailTaken()
				}
				return err
			}
			if err := audit.By(by.ID, "account.email_changed").On("account", owner.ID).Record(ctx, tx.Client()); err != nil {
				return err
			}
			return l.send(ctx, tx.Client(), owner, purposeActivation, asksForTerms)
		}
		if err := audit.By(by.ID, "account.email_change_requested").On("account", owner.ID).Record(ctx, tx.Client()); err != nil {
			return err
		}
		warned = owner.Email
		code := tx.VerificationCode.Create().SetAccountID(owner.ID).SetPurpose(purposeEmailChange).SetNewEmail(email)
		return l.mailLink(ctx, code, email, "/confirm-email", "Xác nhận email đăng nhập mới",
			"Phòng khám vừa đổi email đăng nhập của bạn sang địa chỉ này. Mở đường dẫn và nhập mật khẩu hiện tại để xác nhận:")
	})
	if err != nil || warned == "" {
		return err
	}
	// They may no longer read the old address, so it failing changes nothing.
	err = l.Mailer.Send(ctx, mailer.Message{
		To: warned, Subject: "Yêu cầu đổi email đăng nhập",
		Text: "Phòng khám vừa nhận yêu cầu đổi email đăng nhập của bạn sang địa chỉ khác. Email chỉ đổi sau khi địa chỉ mới " +
			"được xác nhận bằng mật khẩu của bạn.\n\nNếu bạn không yêu cầu, hãy đổi mật khẩu và báo cho phòng khám.",
	})
	if err != nil {
		slog.ErrorContext(ctx, "email change warning failed", "account_id", accountID, "err", err)
	}
	return nil
}

type ConfirmEmailInput struct {
	Body struct {
		Token    string `json:"token" minLength:"1" maxLength:"100" doc:"From the emailed link"`
		Password string `json:"password" minLength:"1" maxLength:"128" doc:"The account's current one"`
	}
}

func (f *Feature) confirmEmail(ctx context.Context, in *ConfirmEmailInput) (*struct{}, error) {
	invalidErr := rest.Refuse("link_used", "Đường dẫn không đúng, đã dùng hoặc đã hết hạn. Hãy nhờ phòng khám gửi lại.")
	failedErr := huma.Error500InternalServerError("Không đổi được email. Hãy thử lại.")
	code, err := f.DB.VerificationCode.Query().Where(
		verificationcode.CodeHashEQ(authn.HashToken(in.Body.Token)), verificationcode.PurposeEQ(purposeEmailChange),
		verificationcode.ConsumedAtIsNil(), verificationcode.ExpiresAtGT(time.Now()),
	).WithAccount().Only(ctx)
	if ent.IsNotFound(err) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "email change lookup failed", "err", err)
		return nil, failedErr
	}
	owner := code.Edges.Account
	if owner.Status == account.StatusSuspended || code.NewEmail == nil {
		return nil, invalidErr
	}
	if !f.Limiter.Allow(fmt.Sprintf("confirm-email:%d", owner.ID), 5, 15*time.Minute) {
		return nil, huma.Error429TooManyRequests("Bạn thử quá nhiều lần. Hãy thử lại sau 15 phút.")
	}
	isRight, err := authn.VerifyPassword(in.Body.Password, owner.Password)
	if err != nil {
		slog.ErrorContext(ctx, "email change password check failed", "account_id", owner.ID, "err", err)
		return nil, failedErr
	}
	if !isRight {
		_ = audit.By(owner.ID, "account.email_changed").On("account", owner.ID).Denied().Record(ctx, f.DB)
		return nil, rest.Invalid("password", "Mật khẩu không đúng.")
	}
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		now := time.Now()
		used, err := tx.VerificationCode.Update().Where(verificationcode.IDEQ(code.ID), verificationcode.ConsumedAtIsNil()).
			SetConsumedAt(now).Save(ctx)
		if err != nil {
			return err
		}
		if used == 0 {
			return errCodeUsed
		}
		// Whoever reads the old address must not use what was sent there.
		err = tx.VerificationCode.Update().Where(verificationcode.AccountIDEQ(owner.ID), verificationcode.ConsumedAtIsNil()).
			SetConsumedAt(now).Exec(ctx)
		if err != nil {
			return err
		}
		if err := tx.Account.UpdateOneID(owner.ID).SetEmail(*code.NewEmail).SetEmailVerifiedAt(now).Exec(ctx); err != nil {
			return err
		}
		return audit.By(owner.ID, "account.email_changed").On("account", owner.ID).Record(ctx, tx.Client())
	})
	switch {
	case errors.Is(err, errCodeUsed):
		return nil, invalidErr
	case ent.IsConstraintError(err):
		return nil, rest.Refuse("email_taken", "Email này vừa được dùng cho tài khoản khác. Hãy liên hệ phòng khám.")
	case err != nil:
		slog.ErrorContext(ctx, "email change failed", "account_id", owner.ID, "err", err)
		return nil, failedErr
	}
	return nil, nil
}
