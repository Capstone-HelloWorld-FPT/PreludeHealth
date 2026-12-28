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
)

const (
	maxFailedLogins = 5
	lockDuration    = 15 * time.Minute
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
		return nil, huma.Error429TooManyRequests("Too many sign-in attempts.")
	}

	invalidErr := huma.Error401Unauthorized("Invalid credentials.")
	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, invalidErr
	}
	if err != nil {
		slog.ErrorContext(ctx, "login lookup failed", "err", err)
		return nil, huma.Error500InternalServerError("Failed to sign in.")
	}

	now := time.Now()
	if acc.Status == account.StatusSuspended || (acc.LockedUntil != nil && acc.LockedUntil.After(now)) {
		_ = audit.By(acc.ID, "auth.login_blocked").Denied().Record(ctx, f.DB)
		return nil, invalidErr
	}

	valid, err := authn.VerifyPassword(in.Body.Password, acc.Password)
	if err != nil || !valid {
		upd := f.DB.Account.UpdateOneID(acc.ID)
		if acc.FailedLoginCount+1 >= maxFailedLogins {
			// Counting starts over, or one typo after the wait would lock the account again.
			upd.SetLockedUntil(now.Add(lockDuration)).SetFailedLoginCount(0)
		} else {
			upd.AddFailedLoginCount(1)
		}
		_ = upd.Exec(ctx)
		_ = audit.By(acc.ID, "auth.login_failed").Denied().Record(ctx, f.DB)
		return nil, invalidErr
	}

	acc, err = f.DB.Account.UpdateOneID(acc.ID).SetFailedLoginCount(0).ClearLockedUntil().Save(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "login reset failed", "err", err)
		return nil, huma.Error500InternalServerError("Failed to sign in.")
	}
	return f.issueSession(ctx, acc)
}
