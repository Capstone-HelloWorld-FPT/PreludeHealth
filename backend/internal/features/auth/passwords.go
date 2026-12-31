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
	"preludehealth/backend/ent/refreshtoken"
	"preludehealth/backend/ent/verificationcode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rest"
)

const purposePasswordReset = "password_reset"

var errCodeUsed = errors.New("auth: the code was just used")

// replacePassword uses up the code that was emailed to the account's owner, which proves the address too.
func replacePassword(ctx context.Context, tx *ent.Client, code *ent.VerificationCode, password, action string) error {
	used, err := tx.VerificationCode.Update().Where(verificationcode.IDEQ(code.ID), verificationcode.ConsumedAtIsNil()).
		SetConsumedAt(time.Now()).Save(ctx)
	if err != nil {
		return err
	}
	if used == 0 {
		return errCodeUsed
	}
	if err := tx.Account.UpdateOneID(code.AccountID).SetEmailVerifiedAt(time.Now()).Exec(ctx); err != nil {
		return err
	}
	return setPassword(ctx, tx, code.AccountID, password, action)
}

// setPassword ends every session and every other emailed way to set the password, and opens a locked sign-in.
func setPassword(ctx context.Context, tx *ent.Client, accountID int64, password, action string) error {
	hashed, err := authn.HashPassword(password)
	if err != nil {
		return err
	}
	now := time.Now()
	err = tx.Account.UpdateOneID(accountID).SetPassword(hashed).SetFailedLoginCount(0).ClearLockedUntil().Exec(ctx)
	if err != nil {
		return err
	}
	err = tx.VerificationCode.Update().Where(verificationcode.AccountIDEQ(accountID), verificationcode.ConsumedAtIsNil(),
		verificationcode.PurposeIn(purposeActivation, purposePasswordLink, purposePasswordReset)).SetConsumedAt(now).Exec(ctx)
	if err != nil {
		return err
	}
	err = tx.RefreshToken.Update().Where(refreshtoken.AccountIDEQ(accountID), refreshtoken.RevokedAtIsNil()).
		SetRevokedAt(now).Exec(ctx)
	if err != nil {
		return err
	}
	return audit.By(accountID, action).On("account", accountID).Record(ctx, tx)
}

type ForgotPasswordInput struct {
	Body struct {
		Email string `json:"email" format:"email"`
	}
}

// forgotPassword answers the same whoever asks, so it doesn't tell which emails have an account.
func (f *Feature) forgotPassword(ctx context.Context, in *ForgotPasswordInput) (*struct{}, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	// Every code allows three guesses, so few codes keep a stranger from guessing one.
	if !f.Limiter.Allow("forgot:"+email, 5, time.Hour) {
		return nil, huma.Error429TooManyRequests("Bạn đã xin mã quá nhiều lần. Hãy thử lại sau, hoặc đến quầy lễ tân.")
	}
	if err := f.sendResetCode(ctx, email); err != nil {
		slog.ErrorContext(ctx, "forgotten password failed", "err", err)
		return nil, huma.Error500InternalServerError("Không gửi được mã. Hãy thử lại.")
	}
	return nil, nil
}

func (f *Feature) sendResetCode(ctx context.Context, email string) error {
	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email), account.StatusEQ(account.StatusActive)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if may, err := f.mayResetByCode(ctx, acc); err != nil || !may {
		return err
	}
	code, hash, err := authn.GenerateOTP()
	if err != nil {
		return err
	}
	now := time.Now()
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		err := tx.VerificationCode.Update().Where(verificationcode.AccountIDEQ(acc.ID),
			verificationcode.PurposeEQ(purposePasswordReset), verificationcode.ConsumedAtIsNil()).SetConsumedAt(now).Exec(ctx)
		if err != nil {
			return err
		}
		return tx.VerificationCode.Create().SetAccountID(acc.ID).SetPurpose(purposePasswordReset).SetCodeHash(hash).
			SetExpiresAt(now.Add(f.OTPTTL)).Exec(ctx)
	})
	if err != nil {
		return err
	}
	// Not waited for: the time it takes would tell that the account exists.
	background := context.WithoutCancel(ctx)
	go func() {
		if err := f.Mailer.SendPasswordResetOTP(background, acc.Email, code, f.OTPTTL); err != nil {
			slog.ErrorContext(background, "password reset email failed", "account_id", acc.ID, "err", err)
		}
	}()
	return nil
}

// mayResetByCode: staff get a link from the administrator instead, except super admins, who may have nobody above them.
// Whoever never set a password uses the link they were sent, where they accept the terms.
func (f *Feature) mayResetByCode(ctx context.Context, acc *ent.Account) (bool, error) {
	isAwaiting, err := IsAwaitingActivation(ctx, f.DB, acc.ID)
	if err != nil || isAwaiting {
		return false, err
	}
	if f.Checker.IsSuperAdmin(acc) {
		return true, nil
	}
	isStaff, err := f.Checker.IsStaff(ctx, acc)
	return !isStaff, err
}

type ResetPasswordInput struct {
	Body struct {
		Email    string `json:"email" format:"email"`
		Code     string `json:"code" minLength:"6" maxLength:"6"`
		Password string `json:"password" minLength:"8" maxLength:"128"`
	}
}

func (f *Feature) resetPassword(ctx context.Context, in *ResetPasswordInput) (*struct{}, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.Limiter.Allow("reset:"+email, 6, time.Minute) {
		return nil, huma.Error429TooManyRequests("Bạn thử quá nhiều lần. Hãy thử lại sau.")
	}
	invalidErr := rest.Invalid("code", "Mã không đúng, đã hết hạn hoặc đã nhập sai quá 3 lần.")
	failedErr := huma.Error500InternalServerError("Không đặt lại được mật khẩu. Hãy thử lại.")
	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email), account.StatusEQ(account.StatusActive)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "password reset lookup failed", "err", err)
		return nil, failedErr
	}
	code, err := f.guess(ctx, acc.ID, purposePasswordReset, in.Body.Code)
	if err != nil {
		slog.ErrorContext(ctx, "password reset guess failed", "account_id", acc.ID, "err", err)
		return nil, failedErr
	}
	if code == nil {
		_ = audit.By(acc.ID, "account.password_reset").On("account", acc.ID).Denied().Record(ctx, f.DB)
		return nil, invalidErr
	}
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		return replacePassword(ctx, tx.Client(), code, in.Body.Password, "account.password_reset")
	})
	if errors.Is(err, errCodeUsed) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "password reset failed", "account_id", acc.ID, "err", err)
		return nil, failedErr
	}
	return nil, nil
}

type ChangePasswordInput struct {
	Body struct {
		CurrentPassword string `json:"current_password" minLength:"1" maxLength:"128"`
		NewPassword     string `json:"new_password" minLength:"8" maxLength:"128"`
	}
}

// changePassword signs the person out everywhere, here too.
func (f *Feature) changePassword(ctx context.Context, acc *ent.Account, in *ChangePasswordInput) (*struct{}, error) {
	if !f.Limiter.Allow(fmt.Sprintf("change-password:%d", acc.ID), 5, 15*time.Minute) {
		return nil, huma.Error429TooManyRequests("Bạn thử quá nhiều lần. Hãy thử lại sau 15 phút.")
	}
	isRight, err := authn.VerifyPassword(in.Body.CurrentPassword, acc.Password)
	if err != nil {
		return nil, err
	}
	if !isRight {
		_ = audit.By(acc.ID, "account.password_changed").On("account", acc.ID).Denied().Record(ctx, f.DB)
		return nil, rest.Invalid("current_password", "Mật khẩu hiện tại không đúng.")
	}
	return nil, db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		return setPassword(ctx, tx.Client(), acc.ID, in.Body.NewPassword, "account.password_changed")
	})
}
