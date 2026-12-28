package auth

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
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
	}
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
			Save(ctx)
		if err != nil {
			return nil, err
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
	return f.issueSession(ctx, acc)
}
