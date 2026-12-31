package auth

import (
	"context"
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
)

const (
	maxOTPAttempts     = 3
	purposeEmailVerify = "email_verification"
)

type VerifyEmailInput struct {
	Body struct {
		Email string `json:"email" format:"email"`
		Code  string `json:"code" minLength:"6" maxLength:"6"`
	}
}

type ResendOTPInput struct {
	Body struct {
		Email string `json:"email" format:"email"`
	}
}

// guess returns the newest emailed code if this is it, and nothing if it isn't, has expired or was guessed at too often.
func (f *Feature) guess(ctx context.Context, accountID int64, purpose, code string) (*ent.VerificationCode, error) {
	vc, err := f.DB.VerificationCode.Query().
		Where(
			verificationcode.AccountIDEQ(accountID),
			verificationcode.PurposeEQ(purpose),
			verificationcode.ConsumedAtIsNil(),
			verificationcode.ExpiresAtGT(time.Now()),
		).
		Order(ent.Desc(verificationcode.FieldID)).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Counted before the code is compared, so guesses sent at the same moment can't get past the limit.
	counted, err := f.DB.VerificationCode.Update().
		Where(verificationcode.IDEQ(vc.ID), verificationcode.AttemptsLT(maxOTPAttempts)).
		AddAttempts(1).
		Save(ctx)
	if err != nil || counted == 0 || vc.CodeHash != authn.HashToken(strings.TrimSpace(code)) {
		return nil, err
	}
	return vc, nil
}

func (f *Feature) verifyEmail(ctx context.Context, in *VerifyEmailInput) (*struct{}, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.Limiter.Allow("verify:"+email, 6, time.Minute) {
		return nil, huma.Error429TooManyRequests("Bạn thử xác minh quá nhiều lần. Hãy thử lại sau.")
	}

	invalidErr := huma.Error422UnprocessableEntity("Mã xác minh không đúng hoặc đã hết hạn.")
	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email)).Only(ctx)
	if err != nil {
		return nil, invalidErr
	}
	if acc.EmailVerifiedAt != nil {
		return nil, nil
	}

	vc, err := f.guess(ctx, acc.ID, purposeEmailVerify, in.Body.Code)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không xác minh được email. Hãy thử lại.")
	}
	if vc == nil {
		return nil, invalidErr
	}

	now := time.Now()
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		if err := tx.VerificationCode.UpdateOneID(vc.ID).SetConsumedAt(now).Exec(ctx); err != nil {
			return err
		}
		if err := tx.Account.UpdateOneID(acc.ID).SetEmailVerifiedAt(now).Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "account.email_verified").On("account", acc.ID).Record(ctx, tx.Client())
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Không xác minh được email. Hãy thử lại.")
	}
	return nil, nil
}

func (f *Feature) resendOTP(ctx context.Context, in *ResendOTPInput) (*struct{}, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.Limiter.Allow("resend:"+email, 3, time.Minute) {
		return nil, huma.Error429TooManyRequests("Hãy chờ một lát trước khi yêu cầu mã mới.")
	}

	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email)).Only(ctx)
	if err != nil || acc.EmailVerifiedAt != nil {
		// Return 204 even when unknown/verified to avoid email enumeration.
		return nil, nil
	}

	otpPlain, otpHash, err := authn.GenerateOTP()
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tạo được mã xác minh. Hãy thử lại.")
	}

	now := time.Now()
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		if err := tx.VerificationCode.Update().
			Where(
				verificationcode.AccountIDEQ(acc.ID),
				verificationcode.PurposeEQ(purposeEmailVerify),
				verificationcode.ConsumedAtIsNil(),
			).
			SetConsumedAt(now).
			Exec(ctx); err != nil {
			return err
		}
		return tx.VerificationCode.Create().
			SetAccountID(acc.ID).
			SetPurpose(purposeEmailVerify).
			SetCodeHash(otpHash).
			SetExpiresAt(now.Add(f.OTPTTL)).
			Exec(ctx)
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Không gửi được mã xác minh. Hãy thử lại.")
	}
	if f.Mailer != nil {
		// The person can ask for another code, so a failed email doesn't fail the request.
		if err := f.Mailer.SendVerificationOTP(ctx, acc.Email, otpPlain, f.OTPTTL); err != nil {
			slog.ErrorContext(ctx, "verification email failed", "account_id", acc.ID, "err", err)
		}
	}
	return nil, nil
}
