package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/verificationcode"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rest"
)

type ActivateInput struct {
	Body struct {
		Token        string `json:"token" minLength:"1" maxLength:"100" doc:"From the emailed link"`
		Password     string `json:"password" minLength:"8" maxLength:"128"`
		AcceptsTerms bool   `json:"accepts_terms,omitempty" doc:"Patients and whoever represents them have to, the first time"`
	}
}

// activate sets the password from an emailed link: the first one, or a new one.
func (f *Feature) activate(ctx context.Context, in *ActivateInput) (*struct{}, error) {
	invalidErr := rest.Refuse("link_used", "Đường dẫn không đúng, đã dùng hoặc đã hết hạn. Hãy nhờ phòng khám gửi lại.")
	failedErr := huma.Error500InternalServerError("Không đặt được mật khẩu. Hãy thử lại.")
	code, err := f.DB.VerificationCode.Query().Where(
		verificationcode.CodeHashEQ(authn.HashToken(in.Body.Token)),
		verificationcode.PurposeIn(purposeActivation, purposePasswordLink),
		verificationcode.ConsumedAtIsNil(), verificationcode.ExpiresAtGT(time.Now()),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "activation lookup failed", "err", err)
		return nil, failedErr
	}
	action, asksForTerms := "account.password_reset", false
	if code.Purpose == purposeActivation {
		action = "account.activated"
		if asksForTerms, err = mustAcceptTerms(ctx, f.DB, code.AccountID); err != nil {
			slog.ErrorContext(ctx, "activation lookup failed", "err", err)
			return nil, failedErr
		}
	}
	if asksForTerms && !in.Body.AcceptsTerms {
		return nil, errTermsNotAccepted()
	}
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		if asksForTerms {
			err := tx.Account.UpdateOneID(code.AccountID).SetTermsVersion(TermsVersion).SetTermsAcceptedAt(time.Now()).Exec(ctx)
			if err != nil {
				return err
			}
		}
		return replacePassword(ctx, tx.Client(), code, in.Body.Password, action)
	})
	if errors.Is(err, errCodeUsed) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "activation failed", "account_id", code.AccountID, "err", err)
		return nil, failedErr
	}
	return nil, nil
}
