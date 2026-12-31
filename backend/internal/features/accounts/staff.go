package accounts

import (
	"context"
	"strings"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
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
	id, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (int64, error) {
		created, err := f.Passwords.Create(ctx, tx.Client(), acc, auth.NewAccount{
			FirstName: in.Body.FirstName, MiddleName: in.Body.MiddleName, LastName: in.Body.LastName, Email: in.Body.Email,
		})
		if ent.IsConstraintError(err) {
			return 0, rest.Invalid("email", "Email này đã có tài khoản. Hãy gán vai trò cho tài khoản đó.")
		}
		if err != nil {
			return 0, err
		}
		return created.ID, f.Passwords.SendFirst(ctx, tx.Client(), created, false)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, id)
}

// sendPasswordLink is also how staff who forgot their password get a new one.
func (f *Feature) sendPasswordLink(ctx context.Context, acc *ent.Account, in *PathInput) (*struct{}, error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	return nil, f.Passwords.Resend(ctx, acc, in.AccountID, false)
}

type ChangeEmailInput struct {
	PathInput
	Body struct {
		Email string `json:"email" format:"email" maxLength:"255"`
	}
}

func (f *Feature) changeEmail(ctx context.Context, acc *ent.Account, in *ChangeEmailInput) (*struct{}, error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	target, err := f.DB.Account.Get(ctx, in.AccountID)
	if err != nil {
		return nil, err
	}
	if f.Checker.IsSuperAdmin(target) {
		return nil, rest.Refuse("super_admin", "Quản trị viên cấp cao được đặt theo email trên máy chủ nên không đổi email ở đây.")
	}
	return nil, f.Passwords.ChangeEmail(ctx, acc, in.AccountID, in.Body.Email, false)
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
