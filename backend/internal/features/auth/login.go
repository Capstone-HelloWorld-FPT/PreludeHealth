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
	"preludehealth/backend/internal/platform/settings"
)

type LoginInput struct {
	Body struct {
		Email    string `json:"email" format:"email"`
		Password string `json:"password" minLength:"1"`
	}
}

func (f *Feature) login(ctx context.Context, in *LoginInput) (*SessionResponse, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.Limiter.Allow("login:"+email, 15, time.Minute) {
		return nil, huma.Error429TooManyRequests("Bạn thử đăng nhập quá nhiều lần. Hãy thử lại sau.")
	}

	invalidErr := huma.Error401Unauthorized("Email hoặc mật khẩu không đúng. Nếu đã nhập sai nhiều lần, hãy chờ một lúc rồi thử lại, hoặc đặt lại mật khẩu.")
	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "login lookup failed", "err", err)
		return nil, huma.Error500InternalServerError("Không đăng nhập được. Hãy thử lại.")
	}

	now := time.Now()
	if acc.Status == account.StatusSuspended || (acc.LockedUntil != nil && acc.LockedUntil.After(now)) {
		_ = audit.By(acc.ID, "auth.login_blocked").Denied().Record(ctx, f.DB)
		return nil, invalidErr
	}

	valid, err := authn.VerifyPassword(in.Body.Password, acc.Password)
	if err != nil || !valid {
		maxFailures, err := settings.Number(ctx, f.DB, "login_failures_max")
		if err != nil {
			slog.ErrorContext(ctx, "login setting lookup failed", "err", err)
			return nil, huma.Error500InternalServerError("Không đăng nhập được. Hãy thử lại.")
		}
		lockMinutes, err := settings.Number(ctx, f.DB, "login_lock_minutes")
		if err != nil {
			slog.ErrorContext(ctx, "login setting lookup failed", "err", err)
			return nil, huma.Error500InternalServerError("Không đăng nhập được. Hãy thử lại.")
		}
		// The database counts, so guesses sent at the same time all count.
		acc, err = f.DB.Account.UpdateOneID(acc.ID).AddFailedLoginCount(1).Save(ctx)
		if err == nil && int(acc.FailedLoginCount) >= maxFailures {
			// Counting starts over, or one typo after the wait would lock the account again.
			err = acc.Update().SetLockedUntil(now.Add(time.Duration(lockMinutes) * time.Minute)).SetFailedLoginCount(0).Exec(ctx)
		}
		if err != nil {
			slog.ErrorContext(ctx, "login failure count failed", "err", err)
			return nil, huma.Error500InternalServerError("Không đăng nhập được. Hãy thử lại.")
		}
		_ = audit.By(acc.ID, "auth.login_failed").Denied().Record(ctx, f.DB)
		return nil, invalidErr
	}

	acc, err = f.DB.Account.UpdateOneID(acc.ID).SetFailedLoginCount(0).ClearLockedUntil().Save(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "login reset failed", "err", err)
		return nil, huma.Error500InternalServerError("Không đăng nhập được. Hãy thử lại.")
	}
	return f.issueSession(ctx, acc, true)
}
