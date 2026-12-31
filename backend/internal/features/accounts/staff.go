package accounts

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
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

const activationTTL = 24 * time.Hour

var isUnusedActivation = verificationcode.And(
	verificationcode.PurposeEQ(auth.PurposeActivation), verificationcode.ConsumedAtIsNil(),
)

type Name struct {
	FirstName  string `json:"first_name" minLength:"1" maxLength:"100" pattern:"\\S" patternDescription:"some text"`
	MiddleName string `json:"middle_name,omitempty" maxLength:"100"`
	LastName   string `json:"last_name" minLength:"1" maxLength:"100" pattern:"\\S" patternDescription:"some text"`
}

type CreateInput struct {
	Body struct {
		Name
		Email string `json:"email" format:"email" maxLength:"255"`
	}
}

type accountBody struct {
	Account ManagedAccountDTO `json:"account"`
}

func (f *Feature) show(ctx context.Context, id int64) (*rest.Body[accountBody], error) {
	a, err := withDetails(f.DB.Account.Query().Where(account.IDEQ(id))).Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(accountBody{toManagedAccountDTO(f.Checker, a)})
}

// create makes an account nobody can sign in to until its owner sets a password through the emailed link.
func (f *Feature) create(ctx context.Context, acc *ent.Account, in *CreateInput) (*rest.Body[accountBody], error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	_, unknownPassword, err := authn.GenerateOpaqueToken()
	if err != nil {
		return nil, err
	}
	hashed, err := authn.HashPassword(unknownPassword)
	if err != nil {
		return nil, err
	}
	id, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (int64, error) {
		create := tx.Account.Create().SetFirstName(strings.TrimSpace(in.Body.FirstName)).
			SetLastName(strings.TrimSpace(in.Body.LastName)).
			SetEmail(strings.ToLower(strings.TrimSpace(in.Body.Email))).SetPassword(hashed)
		if middle := strings.TrimSpace(in.Body.MiddleName); middle != "" {
			create.SetMiddleName(middle)
		}
		created, err := create.Save(ctx)
		if ent.IsConstraintError(err) {
			return 0, rest.Invalid("email", "Email này đã có tài khoản. Hãy gán vai trò cho tài khoản đó.")
		}
		if err != nil {
			return 0, err
		}
		if err := audit.By(acc.ID, "account.created").On("account", created.ID).Record(ctx, tx.Client()); err != nil {
			return 0, err
		}
		return created.ID, f.sendActivation(ctx, tx.Client(), created)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, id)
}

// sendActivation emails last, so a failed email undoes the caller's transaction.
func (f *Feature) sendActivation(ctx context.Context, tx *ent.Client, to *ent.Account) error {
	if f.WebURL == "" {
		return rest.NotConnected("máy chủ chưa có địa chỉ trang web (WEB_URL) để gửi đường dẫn kích hoạt")
	}
	token, hash, err := authn.GenerateOpaqueToken()
	if err != nil {
		return err
	}
	err = tx.VerificationCode.Create().SetAccountID(to.ID).SetPurpose(auth.PurposeActivation).SetCodeHash(hash).
		SetExpiresAt(time.Now().Add(activationTTL)).Exec(ctx)
	if err != nil {
		return err
	}
	// After "#", so the token never reaches a server's log.
	link := strings.TrimSuffix(f.WebURL, "/") + "/activate#" + token
	err = f.Mailer.Send(ctx, mailer.Message{
		To: to.Email, Subject: "Kích hoạt tài khoản nhân viên",
		Text: fmt.Sprintf("Phòng khám đã tạo tài khoản cho bạn. Mở đường dẫn này để đặt mật khẩu:\n\n%s\n\n"+
			"Đường dẫn dùng được một lần, trong %d giờ. Nếu bạn không làm việc tại phòng khám, hãy bỏ qua email này.",
			link, int(activationTTL.Hours())),
	})
	if err != nil {
		slog.ErrorContext(ctx, "activation email failed", "account_id", to.ID, "err", err)
		return huma.Error502BadGateway("Không gửi được email kích hoạt nên chưa lưu gì. Hãy thử lại.")
	}
	return nil
}

// resendActivation is only for whoever never set a password, or it would reset somebody's.
func (f *Feature) resendActivation(ctx context.Context, acc *ent.Account, in *PathInput) (*struct{}, error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	if !f.Limiter.Allow(fmt.Sprintf("activation:%d", in.AccountID), 1, time.Minute) {
		return nil, huma.Error429TooManyRequests("Vừa gửi email cho người này. Hãy chờ một phút rồi gửi lại.")
	}
	return nil, db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		target, err := tx.Account.Get(ctx, in.AccountID)
		if err != nil {
			return err
		}
		// Only the newest link works.
		replaced, err := tx.VerificationCode.Delete().Where(verificationcode.AccountIDEQ(target.ID), isUnusedActivation).Exec(ctx)
		if err != nil {
			return err
		}
		if replaced == 0 {
			return rest.Refuse("already_active", "Tài khoản này đã được kích hoạt.")
		}
		if err := audit.By(acc.ID, "account.activation_sent").On("account", target.ID).Record(ctx, tx.Client()); err != nil {
			return err
		}
		return f.sendActivation(ctx, tx.Client(), target)
	})
}

type RenameInput struct {
	PathInput
	Body Name
}

func (f *Feature) rename(ctx context.Context, acc *ent.Account, in *RenameInput) (*rest.Body[accountBody], error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	err := db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		update := tx.Account.UpdateOneID(in.AccountID).
			SetFirstName(strings.TrimSpace(in.Body.FirstName)).SetLastName(strings.TrimSpace(in.Body.LastName))
		if middle := strings.TrimSpace(in.Body.MiddleName); middle != "" {
			update.SetMiddleName(middle)
		} else {
			update.ClearMiddleName()
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "account.renamed").On("account", in.AccountID).Record(ctx, tx.Client())
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, in.AccountID)
}

// lockWork takes effect on the next request: permissions are read each time. Their patients and bookings stay until
// somebody hands them over.
func (f *Feature) lockWork(ctx context.Context, acc *ent.Account, in *PathInput) (*struct{}, error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	if in.AccountID == acc.ID {
		return nil, rest.Refuse("own_account", "Bạn không thể tự khóa phần làm việc của mình.")
	}
	target, err := f.DB.Account.Get(ctx, in.AccountID)
	if err != nil {
		return nil, err
	}
	if f.Checker.IsSuperAdmin(target) {
		return nil, rest.Refuse("super_admin", "Quản trị viên cấp cao được đặt trên máy chủ nên không khóa được ở đây.")
	}
	return nil, f.changePractising(ctx, in.AccountID, func(tx *ent.Client) error {
		locked, err := tx.Account.Update().Where(account.IDEQ(in.AccountID), account.WorkLockedAtIsNil()).
			SetWorkLockedAt(time.Now()).Save(ctx)
		if err != nil || locked == 0 {
			return err
		}
		return audit.By(acc.ID, "account.work_locked").On("account", in.AccountID).Record(ctx, tx)
	})
}

// changePractising also notes what the health authority has to be told, when the account is a doctor or therapist.
func (f *Feature) changePractising(ctx context.Context, accountID int64, change func(db *ent.Client) error) error {
	return f.Clinic.InTx(ctx, func(db *ent.Client) error {
		if _, err := db.Account.Query().Where(account.IDEQ(accountID)).ForUpdate().Only(ctx); err != nil {
			return err
		}
		practised, err := care.Practises(ctx, db, accountID)
		if err != nil {
			return err
		}
		if err := change(db); err != nil {
			return err
		}
		return f.Clinic.PractisingChanged(ctx, db, accountID, practised)
	})
}

func (f *Feature) unlockWork(ctx context.Context, acc *ent.Account, in *PathInput) (*struct{}, error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	if _, err := f.DB.Account.Get(ctx, in.AccountID); err != nil {
		return nil, err
	}
	return nil, f.changePractising(ctx, in.AccountID, func(tx *ent.Client) error {
		unlocked, err := tx.Account.Update().Where(account.IDEQ(in.AccountID), account.WorkLockedAtNotNil()).
			ClearWorkLockedAt().Save(ctx)
		if err != nil || unlocked == 0 {
			return err
		}
		return audit.By(acc.ID, "account.work_unlocked").On("account", in.AccountID).Record(ctx, tx)
	})
}
