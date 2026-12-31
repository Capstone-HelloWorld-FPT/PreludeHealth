package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/verificationcode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
)

// PurposeActivation marks the code in the link that sets the first password of an account the clinic created.
const PurposeActivation = "account_activation"

var errUsedActivation = errors.New("auth: activation link was just used")

type ActivateInput struct {
	Body struct {
		Token    string `json:"token" minLength:"1" maxLength:"100" doc:"From the emailed link"`
		Password string `json:"password" minLength:"8" maxLength:"128"`
	}
}

func (f *Feature) activate(ctx context.Context, in *ActivateInput) (*struct{}, error) {
	invalidErr := huma.Error409Conflict("Đường dẫn kích hoạt không đúng, đã dùng hoặc đã hết hạn. Hãy nhờ Quản trị gửi lại.")
	failedErr := huma.Error500InternalServerError("Không kích hoạt được tài khoản. Hãy thử lại.")
	now := time.Now()
	isUsable := verificationcode.And(
		verificationcode.CodeHashEQ(authn.HashToken(in.Body.Token)), verificationcode.PurposeEQ(PurposeActivation),
		verificationcode.ConsumedAtIsNil(), verificationcode.ExpiresAtGT(now),
	)
	code, err := f.DB.VerificationCode.Query().Where(isUsable).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "activation lookup failed", "err", err)
		return nil, failedErr
	}
	hashed, err := authn.HashPassword(in.Body.Password)
	if err != nil {
		return nil, failedErr
	}
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		used, err := tx.VerificationCode.Update().Where(verificationcode.IDEQ(code.ID), isUsable).SetConsumedAt(now).Save(ctx)
		if err != nil {
			return err
		}
		if used == 0 {
			return errUsedActivation
		}
		// Only the owner of the address has the link, so it proves the email too.
		err = tx.Account.UpdateOneID(code.AccountID).SetPassword(hashed).SetEmailVerifiedAt(now).
			SetFailedLoginCount(0).ClearLockedUntil().Exec(ctx)
		if err != nil {
			return err
		}
		return audit.By(code.AccountID, "account.activated").On("account", code.AccountID).Record(ctx, tx.Client())
	})
	if errors.Is(err, errUsedActivation) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "activation failed", "account_id", code.AccountID, "err", err)
		return nil, failedErr
	}
	return nil, nil
}
