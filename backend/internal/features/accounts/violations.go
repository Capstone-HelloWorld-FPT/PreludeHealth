package accounts

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/accountviolation"
	"preludehealth/backend/ent/refreshtoken"
	"preludehealth/backend/internal/features/clinicsettings"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ViolationDTO struct {
	ID           uuid.UUID  `json:"id"`
	Category     string     `json:"category" enum:"terms,unshared_data,others_account"`
	Outcome      string     `json:"outcome" enum:"warned,locked"`
	Reason       string     `json:"reason"`
	Evidence     string     `json:"evidence"`
	CreatedAt    time.Time  `json:"created_at"`
	IsEmailed    bool       `json:"is_emailed" doc:"Whether the owner got the email about the lock. Otherwise the clinic has to tell them on paper"`
	UnlockGround *string    `json:"unlock_ground" enum:"complaint_upheld,promised"`
	UnlockNote   *string    `json:"unlock_note"`
	UnlockedAt   *time.Time `json:"unlocked_at"`
}

func toViolationDTO(v *ent.AccountViolation) ViolationDTO {
	return ViolationDTO{
		v.ID, string(v.Category), string(v.Outcome), v.Reason, v.Evidence, v.CreatedAt, v.EmailedAt != nil,
		(*string)(v.UnlockGround), v.UnlockNote, v.UnlockedAt,
	}
}

type violationsBody struct {
	Violations []ViolationDTO `json:"violations" doc:"Newest first"`
}

func (f *Feature) listViolations(ctx context.Context, acc *ent.Account, in *PathInput) (*rest.Body[violationsBody], error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	if _, err := f.DB.Account.Get(ctx, in.AccountID); err != nil {
		return nil, err
	}
	rows, err := f.DB.AccountViolation.Query().Where(accountviolation.AccountIDEQ(in.AccountID)).
		Order(ent.Desc(accountviolation.FieldCreatedAt, accountviolation.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ViolationDTO, len(rows))
	for i, v := range rows {
		out[i] = toViolationDTO(v)
	}
	return rest.OK(violationsBody{out})
}

type RecordViolationInput struct {
	PathInput
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		Category  string    `json:"category" enum:"terms,unshared_data,others_account" doc:"Trying to see data nobody shared, or using somebody else's account, locks at once"`
		Reason    string    `json:"reason" minLength:"1" pattern:"\\S" maxLength:"1000" doc:"The owner reads it, by email when it locks: nothing about anybody's health"`
		Evidence  string    `json:"evidence" minLength:"1" pattern:"\\S" maxLength:"5000" doc:"Only for the clinic"`
	}
}

type violationBody struct {
	Violation ViolationDTO `json:"violation"`
}

// recordViolation warns the first time and locks the next, or at once when it's serious. Only signing in stops: the
// treatment, the consents and the record stay as they are.
func (f *Feature) recordViolation(ctx context.Context, acc *ent.Account, in *RecordViolationInput) (*rest.Body[violationBody], error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	id, err := f.Clinic.Once(ctx, acc.ID, in.Body.ClientKey, "account.violation", func(db *ent.Client) (uuid.UUID, error) {
		// Two violations at once wait for each other, or both would only warn.
		owner, err := db.Account.Query().Where(account.IDEQ(in.AccountID)).ForUpdate().Only(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		isStaff, err := f.Checker.In(db).IsStaff(ctx, owner)
		if err != nil {
			return uuid.Nil, err
		}
		if isStaff {
			return uuid.Nil, rest.Refuse("staff_account", "Đây là tài khoản của nhân viên. Hãy khóa phần làm việc trước.")
		}
		if owner.Status == account.StatusSuspended {
			return uuid.Nil, rest.Refuse("suspended", "Tài khoản này đang bị khóa.")
		}
		category := accountviolation.Category(in.Body.Category)
		locks := category != accountviolation.CategoryTerms
		if !locks {
			// What a complaint showed to be wrong doesn't count.
			locks, err = db.AccountViolation.Query().Where(accountviolation.AccountIDEQ(owner.ID), accountviolation.Or(
				accountviolation.UnlockGroundIsNil(),
				accountviolation.UnlockGroundNEQ(accountviolation.UnlockGroundComplaintUpheld),
			)).Exist(ctx)
			if err != nil {
				return uuid.Nil, err
			}
		}
		outcome, action, reason := accountviolation.OutcomeWarned, "account.warned", strings.TrimSpace(in.Body.Reason)
		if locks {
			outcome, action = accountviolation.OutcomeLocked, "account.locked"
			err = f.lock(ctx, db, owner)
		} else {
			err = f.Clinic.Tell(ctx, db, care.Notice{
				Type: "account.warned", Title: "Nhắc về điều khoản sử dụng",
				Body: reason + "\n\nNếu vi phạm lại, tài khoản sẽ bị khóa. Nếu thấy lời nhắc không đúng, bạn có thể gửi khiếu nại.",
			}, owner.ID)
		}
		if err != nil {
			return uuid.Nil, err
		}
		v, err := db.AccountViolation.Create().SetAccountID(owner.ID).SetCategory(category).SetOutcome(outcome).
			SetReason(reason).SetEvidence(strings.TrimSpace(in.Body.Evidence)).SetRecordedBy(acc.ID).
			SetCreatedAt(f.Clinic.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		return v.ID, audit.By(acc.ID, action).On("account", owner.ID).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	v, err := f.DB.AccountViolation.Query().Where(accountviolation.IDEQ(id)).WithAccount().Only(ctx)
	if err != nil {
		return nil, err
	}
	if v.Outcome == accountviolation.OutcomeLocked && v.EmailedAt == nil && v.UnlockedAt == nil {
		v = f.emailLock(ctx, v)
	}
	return rest.OK(violationBody{toViolationDTO(v)})
}

func (f *Feature) lock(ctx context.Context, db *ent.Client, owner *ent.Account) error {
	if err := owner.Update().SetStatus(account.StatusSuspended).Exec(ctx); err != nil {
		return err
	}
	// Unlocking doesn't bring the old sessions back.
	return db.RefreshToken.Update().Where(refreshtoken.AccountIDEQ(owner.ID), refreshtoken.RevokedAtIsNil()).
		SetRevokedAt(time.Now()).Exec(ctx)
}

// emailLock runs after the lock is saved: an email that fails must not keep the account open. The clinic then tells the
// owner on paper.
func (f *Feature) emailLock(ctx context.Context, v *ent.AccountViolation) *ent.AccountViolation {
	owner := v.Edges.Account
	if owner.EmailVerifiedAt == nil {
		// The address may be somebody else's.
		return v
	}
	phone, err := clinicsettings.Phone(ctx, f.DB)
	if err != nil {
		slog.ErrorContext(ctx, "clinic phone lookup failed", "err", err)
	}
	where := "tại quầy lễ tân hoặc qua điện thoại của phòng khám"
	if phone != "" {
		where += ": " + phone
	}
	err = f.Passwords.Mailer.Send(ctx, mailer.Message{
		To: owner.Email, Subject: "Tài khoản của bạn đã bị khóa", Key: "violation/" + v.ID.String(),
		Text: fmt.Sprintf("Phòng khám đã khóa tài khoản PreludeHealth của bạn.\n\nLý do: %s\n\n"+
			"Việc khám và tập tại phòng khám không thay đổi. Hồ sơ và những điều bạn đã đồng ý được giữ nguyên.\n\n"+
			"Nếu thấy việc khóa không đúng, bạn có thể gửi khiếu nại %s.", v.Reason, where),
	})
	if err != nil {
		slog.ErrorContext(ctx, "account lock email failed", "account_id", owner.ID, "err", err)
		return v
	}
	saved, err := v.Update().SetEmailedAt(f.Clinic.Now()).Save(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "account lock email not noted", "account_id", owner.ID, "err", err)
		return v
	}
	return saved
}

type UnlockInput struct {
	PathInput
	ViolationID uuid.UUID `path:"violation"`
	Body        struct {
		Ground string `json:"ground" enum:"complaint_upheld,promised" doc:"A complaint showed the lock was wrong, or the owner promised not to do it again"`
		Note   string `json:"note" minLength:"1" pattern:"\\S" maxLength:"1000"`
	}
}

func (f *Feature) unlock(ctx context.Context, acc *ent.Account, in *UnlockInput) (*rest.Body[violationBody], error) {
	if err := f.Checker.RequireAny(ctx, acc, rbac.AccountsUpdate); err != nil {
		return nil, err
	}
	var v *ent.AccountViolation
	err := f.Clinic.InTx(ctx, func(db *ent.Client) error {
		owner, err := db.Account.Query().Where(account.IDEQ(in.AccountID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		v, err = db.AccountViolation.Query().
			Where(accountviolation.IDEQ(in.ViolationID), accountviolation.AccountIDEQ(owner.ID)).Only(ctx)
		if err != nil || v.UnlockedAt != nil {
			return err
		}
		if v.Outcome != accountviolation.OutcomeLocked {
			return rest.Refuse("wrong_state", "Lần vi phạm này chỉ nhắc, không khóa tài khoản.")
		}
		v, err = v.Update().SetUnlockGround(accountviolation.UnlockGround(in.Body.Ground)).
			SetUnlockNote(strings.TrimSpace(in.Body.Note)).SetUnlockedBy(acc.ID).SetUnlockedAt(f.Clinic.Now()).Save(ctx)
		if err != nil {
			return err
		}
		if err := owner.Update().SetStatus(account.StatusActive).Exec(ctx); err != nil {
			return err
		}
		err = f.Clinic.Tell(ctx, db, care.Notice{
			Type: "account.unlocked", Title: "Tài khoản của bạn đã được mở lại",
			Body: "Bạn có thể đăng nhập và dùng ứng dụng như trước.",
		}, owner.ID)
		if err != nil {
			return err
		}
		return audit.By(acc.ID, "account.unlocked").On("account", owner.ID).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(violationBody{toViolationDTO(v)})
}
