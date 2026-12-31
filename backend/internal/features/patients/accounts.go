package patients

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/caregiverinvitation"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

const (
	invitationTTL = 48 * time.Hour
	// A patient has no reason to keep more codes open than this.
	maxOpenInvitations = 5
)

// accountFor finds whose email it is, or makes them an account. A new one still needs its link: call sendFirstLink last.
func (f *Feature) accountFor(
	ctx context.Context, db *ent.Client, by *ent.Account, who auth.NewAccount,
) (owner *ent.Account, isNew bool, err error) {
	owner, err = db.Account.Query().Where(account.EmailEQ(strings.ToLower(who.Email))).Only(ctx)
	if ent.IsNotFound(err) {
		owner, err = f.Passwords.Create(ctx, db, by, who)
		return owner, true, err
	}
	if err != nil {
		return nil, false, err
	}
	if owner.Status != account.StatusActive {
		return nil, false, rest.Invalid("account_email", "Tài khoản có email này đang bị khóa.")
	}
	if owner.EmailVerifiedAt == nil {
		// Without a confirmed email, somebody else could have signed up with the address.
		isAwaiting, err := auth.IsAwaitingActivation(ctx, db, owner.ID)
		if err != nil {
			return nil, false, err
		}
		if !isAwaiting {
			return nil, false, rest.Invalid("account_email",
				"Email này có tài khoản nhưng chưa xác minh. Chủ tài khoản cần đăng nhập và xác minh email trước.")
		}
	}
	return owner, false, nil
}

func (f *Feature) sendFirstLink(ctx context.Context, db *ent.Client, invited *ent.Account) error {
	if invited == nil {
		return nil
	}
	return f.Passwords.SendFirst(ctx, db, invited, true)
}

func (f *Feature) sendPatientLink(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	owner, err := f.patientsAccount(ctx, acc, in.ID)
	if err != nil {
		return nil, err
	}
	return nil, f.Passwords.Resend(ctx, acc, owner, true)
}

func (f *Feature) sendRepresentativeLink(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	owner, err := f.representativesAccount(ctx, acc, in.ID)
	if err != nil {
		return nil, err
	}
	return nil, f.Passwords.Resend(ctx, acc, owner, true)
}

type ChangeEmailInput struct {
	rest.ID
	Body struct {
		Email string `json:"email" format:"email" maxLength:"255"`
	}
}

func (f *Feature) changePatientEmail(ctx context.Context, acc *ent.Account, in *ChangeEmailInput) (*struct{}, error) {
	owner, err := f.patientsAccount(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	return nil, f.Passwords.ChangeEmail(ctx, acc, owner, in.Body.Email, true)
}

func (f *Feature) changeRepresentativeEmail(ctx context.Context, acc *ent.Account, in *ChangeEmailInput) (*struct{}, error) {
	owner, err := f.representativesAccount(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	return nil, f.Passwords.ChangeEmail(ctx, acc, owner, in.Body.Email, true)
}

func (f *Feature) patientsAccount(ctx context.Context, acc *ent.Account, id uuid.UUID) (int64, error) {
	person, err := f.DB.Patient.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	return f.managedAccount(ctx, acc, person, person.AccountID)
}

func (f *Feature) representativesAccount(ctx context.Context, acc *ent.Account, id uuid.UUID) (int64, error) {
	named, err := f.DB.Representative.Query().
		Where(representative.IDEQ(id), representative.EndedAtIsNil()).WithPatient().Only(ctx)
	if err != nil {
		return 0, err
	}
	return f.managedAccount(ctx, acc, named.Edges.Patient, named.AccountID)
}

// managedAccount refuses the accounts of staff, which only the administrator looks after.
func (f *Feature) managedAccount(ctx context.Context, acc *ent.Account, about *ent.Patient, accountID *int64) (int64, error) {
	editor := care.Party{Relation: care.Staff, Permission: rbac.PatientsUpdate}
	if _, err := f.Require(ctx, acc, about, "patient", about.ID, editor); err != nil {
		return 0, err
	}
	if accountID == nil {
		return 0, rest.Refuse("no_account", "Người này chưa có tài khoản.")
	}
	owner, err := f.DB.Account.Get(ctx, *accountID)
	if err != nil {
		return 0, err
	}
	isStaff, err := f.Checker.IsStaff(ctx, owner)
	if err != nil {
		return 0, err
	}
	if isStaff {
		return 0, rest.Refuse("staff_account", "Đây là tài khoản của nhân viên. Chỉ Quản trị thay đổi được.")
	}
	return owner.ID, nil
}

type InvitationDTO struct {
	Code      string    `json:"code" doc:"Shown once: only its hash is kept"`
	ExpiresAt time.Time `json:"expires_at"`
}

type invitationBody struct {
	Invitation InvitationDTO `json:"invitation"`
}

// inviteCaregiver only lets a relative sign up. What they may see is a later choice of the patient, which needs their
// consent to share: BE-37 starts from the invitation's used_by.
func (f *Feature) inviteCaregiver(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[invitationBody], error) {
	person, err := f.PatientOf(ctx, acc.ID)
	if err != nil {
		return nil, err
	}
	if _, err := f.Require(ctx, acc, person, "patient", person.ID, care.Party{Relation: care.Decider}); err != nil {
		return nil, err
	}
	maker, err := f.DecisionMakers.For(ctx, f.DB, person.ID)
	if err != nil {
		return nil, err
	}
	if !maker.MayConsentToData {
		return nil, f.Refuse(ctx, acc, person, "patient", person.ID)
	}
	now := f.Now()
	open, err := f.DB.CaregiverInvitation.Query().Where(caregiverinvitation.PatientIDEQ(person.ID),
		caregiverinvitation.UsedAtIsNil(), caregiverinvitation.ExpiresAtGT(now)).Count(ctx)
	if err != nil {
		return nil, err
	}
	if open >= maxOpenInvitations {
		return nil, rest.Refuse("too_many_invitations", "Bạn đang có 5 mã mời chưa dùng. Hãy dùng các mã đó hoặc chờ chúng hết hạn.")
	}
	// 50 bits: too many to guess in two days, and short enough to read out.
	code, expiresAt := rand.Text()[:10], now.Add(invitationTTL)
	err = f.InTx(ctx, func(db *ent.Client) error {
		made, err := db.CaregiverInvitation.Create().SetPatientID(person.ID).SetCodeHash(authn.HashToken(code)).
			SetInvitedBy(acc.ID).SetCreatedAt(now).SetExpiresAt(expiresAt).Save(ctx)
		if err != nil {
			return err
		}
		entry := audit.By(acc.ID, "caregiver.invited").On("caregiver_invitation", made.ID)
		entry.PatientID, entry.OccurredAt = &person.ID, now
		return entry.Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(invitationBody{InvitationDTO{Code: code[:5] + "-" + code[5:], ExpiresAt: expiresAt}})
}
