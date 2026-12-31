package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/caregiverinvitation"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rest"
)

type RegisterInput struct {
	Body struct {
		FirstName     string  `json:"first_name" minLength:"1" maxLength:"100" pattern:"\\S" patternDescription:"some text"`
		MiddleName    *string `json:"middle_name,omitempty" maxLength:"100"`
		LastName      string  `json:"last_name" minLength:"1" maxLength:"100" pattern:"\\S" patternDescription:"some text"`
		BiologicalSex string  `json:"biological_sex" enum:"male,female,intersex"`
		DateOfBirth   string  `json:"date_of_birth" format:"date" doc:"YYYY-MM-DD"`
		Email         string  `json:"email" format:"email" maxLength:"255"`
		Password      string  `json:"password" minLength:"8" maxLength:"128"`

		InvitationCode string `json:"invitation_code,omitempty" maxLength:"40" doc:"From the patient, or whoever decides for them. Only the server's SUPER_ADMINS sign up without one"`
		AcceptsTerms   bool   `json:"accepts_terms"`
	}
}

// invitation is nothing for a code that can't be used. People write codes down with spaces and in small letters.
func (f *Feature) invitation(ctx context.Context, code string) (*ent.CaregiverInvitation, error) {
	code = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
	found, err := f.DB.CaregiverInvitation.Query().Where(
		caregiverinvitation.CodeHashEQ(authn.HashToken(code)),
		caregiverinvitation.UsedAtIsNil(), caregiverinvitation.ExpiresAtGT(time.Now()),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return found, err
}

func (f *Feature) register(ctx context.Context, in *RegisterInput) (*SessionResponse, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.Limiter.Allow("register:"+email, 5, time.Minute) {
		return nil, huma.Error429TooManyRequests("Bạn thử đăng ký quá nhiều lần. Hãy thử lại sau.")
	}
	dateOfBirth, err := ParseDateOfBirth(in.Body.DateOfBirth)
	if err != nil {
		return nil, err
	}
	if !in.Body.AcceptsTerms {
		return nil, errTermsNotAccepted()
	}
	// Checked before the email, so only somebody with a code can learn which emails have an account.
	invitation, err := f.invitation(ctx, in.Body.InvitationCode)
	if err != nil {
		slog.ErrorContext(ctx, "invitation lookup failed", "err", err)
		return nil, huma.Error500InternalServerError("Không kiểm tra được mã mời. Hãy thử lại.")
	}
	invalidCode := rest.Invalid("invitation_code", "Mã mời không đúng, đã dùng hoặc đã hết hạn. Hãy xin người bệnh mã mới.")
	if invitation == nil && !f.Checker.ListsSuperAdmin(email) {
		return nil, invalidCode
	}
	var middleName *string
	if in.Body.MiddleName != nil {
		if trimmed := strings.TrimSpace(*in.Body.MiddleName); trimmed != "" {
			middleName = &trimmed
		}
	}

	hashed, err := authn.HashPassword(in.Body.Password)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không mã hóa được mật khẩu. Hãy thử lại.")
	}
	otpPlain, otpHash, err := authn.GenerateOTP()
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tạo được mã xác minh. Hãy thử lại.")
	}

	acc, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Account, error) {
		created, err := tx.Account.Create().
			SetFirstName(strings.TrimSpace(in.Body.FirstName)).
			SetNillableMiddleName(middleName).
			SetLastName(strings.TrimSpace(in.Body.LastName)).
			SetBiologicalSex(account.BiologicalSex(in.Body.BiologicalSex)).
			SetDateOfBirth(dateOfBirth).
			SetEmail(email).
			SetPassword(hashed).
			SetTermsVersion(TermsVersion).
			SetTermsAcceptedAt(time.Now()).
			Save(ctx)
		if err != nil {
			return nil, err
		}
		if invitation != nil {
			used, err := tx.CaregiverInvitation.Update().
				Where(caregiverinvitation.IDEQ(invitation.ID), caregiverinvitation.UsedAtIsNil()).
				SetUsedBy(created.ID).SetUsedAt(time.Now()).Save(ctx)
			if err != nil {
				return nil, err
			}
			if used == 0 {
				return nil, errCodeUsed
			}
		}
		if err := tx.VerificationCode.Create().
			SetAccountID(created.ID).
			SetPurpose(purposeEmailVerify).
			SetCodeHash(otpHash).
			SetExpiresAt(time.Now().Add(f.OTPTTL)).
			Exec(ctx); err != nil {
			return nil, err
		}
		if err := audit.By(created.ID, "account.registered").On("account", created.ID).Record(ctx, tx.Client()); err != nil {
			return nil, err
		}
		return created, nil
	})
	if err != nil {
		if errors.Is(err, errCodeUsed) {
			return nil, invalidCode
		}
		if ent.IsConstraintError(err) {
			return nil, huma.Error409Conflict("Email này đã được đăng ký tài khoản.")
		}
		return nil, huma.Error500InternalServerError("Không tạo được tài khoản. Hãy thử lại.")
	}

	if f.Mailer != nil {
		// The person can ask for another code, so a failed email doesn't fail the request.
		if err := f.Mailer.SendVerificationOTP(ctx, acc.Email, otpPlain, f.OTPTTL); err != nil {
			slog.ErrorContext(ctx, "verification email failed", "account_id", acc.ID, "err", err)
		}
	}
	return f.issueSession(ctx, acc, true)
}
