package auth

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/refreshtoken"
	"preludehealth/backend/internal/platform/audit"
	pauth "preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/db"
)

const (
	maxFailedLogins = 5
	lockDuration    = 15 * time.Minute
	// refreshLeeway is how long a swapped refresh token still works. A page that is reloaded while it renews its session
	// never gets the new cookie, and would be signed out.
	refreshLeeway = 30 * time.Second
	// dummyPasswordHash matches the Argon2id parameters of HashPassword so unknown emails take the same time as known ones.
	dummyPasswordHash = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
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

type LoginInput struct {
	Body struct {
		Email    string `json:"email" format:"email"`
		Password string `json:"password" minLength:"1"`
	}
}

type SessionResponse struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      struct {
		AccessToken string     `json:"access_token"`
		ExpiresAt   time.Time  `json:"expires_at"`
		Account     AccountDTO `json:"account"`
	}
}

type RefreshInput struct {
	RefreshCookie http.Cookie `cookie:"prelude_session"`
	Body          *struct {
		RefreshToken string `json:"refresh_token,omitempty"`
	}
}

type LogoutInput struct {
	RefreshCookie http.Cookie `cookie:"prelude_session"`
}

type LogoutResponse struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

func (f *Feature) register(ctx context.Context, in *RegisterInput) (*SessionResponse, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.allowAuth(ctx, "register", email, 5, 20) {
		return nil, huma.Error429TooManyRequests("Too many registration attempts.")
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

	hashed, err := pauth.HashPassword(in.Body.Password)
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to hash password.")
	}
	otpPlain, otpHash, err := pauth.GenerateOTP()
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to generate OTP.")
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
			return nil, huma.Error409Conflict("An account with this email already exists.")
		}
		return nil, huma.Error500InternalServerError("Failed to create account.")
	}

	if f.Mailer != nil {
		// The person can ask for another code, so a failed email doesn't fail the request.
		if err := f.Mailer.SendVerificationOTP(ctx, acc.Email, otpPlain, f.OTPTTL); err != nil {
			slog.ErrorContext(ctx, "verification email failed", "account_id", acc.ID, "err", err)
		}
	}
	return f.issueSession(ctx, acc)
}

func (f *Feature) login(ctx context.Context, in *LoginInput) (*SessionResponse, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.allowAuth(ctx, "login", email, 15, 60) {
		return nil, huma.Error429TooManyRequests("Too many sign-in attempts.")
	}

	invalidErr := huma.Error401Unauthorized("Invalid credentials.")
	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email)).Only(ctx)
	if ent.IsNotFound(err) {
		_, _ = pauth.VerifyPassword(in.Body.Password, dummyPasswordHash)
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

	valid, err := pauth.VerifyPassword(in.Body.Password, acc.Password)
	if err != nil || !valid {
		_ = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
			locked, err := tx.Account.Query().Where(account.IDEQ(acc.ID)).ForUpdate().Only(ctx)
			if err != nil {
				return err
			}
			upd := tx.Account.UpdateOneID(locked.ID)
			if locked.FailedLoginCount+1 >= maxFailedLogins {
				// Counting starts over, or one typo after the wait would lock the account again.
				upd.SetLockedUntil(now.Add(lockDuration)).SetFailedLoginCount(0)
			} else {
				upd.AddFailedLoginCount(1)
			}
			if err := upd.Exec(ctx); err != nil {
				return err
			}
			return audit.By(locked.ID, "auth.login_failed").Denied().Record(ctx, tx.Client())
		})
		return nil, invalidErr
	}

	acc, err = f.DB.Account.UpdateOneID(acc.ID).SetFailedLoginCount(0).ClearLockedUntil().Save(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "login reset failed", "err", err)
		return nil, huma.Error500InternalServerError("Failed to sign in.")
	}
	return f.issueSession(ctx, acc)
}

func (f *Feature) refresh(ctx context.Context, in *RefreshInput) (*SessionResponse, error) {
	var raw string
	if in.Body != nil {
		raw = strings.TrimSpace(in.Body.RefreshToken)
	}
	if raw == "" {
		raw = strings.TrimSpace(in.RefreshCookie.Value)
	}
	if raw == "" {
		return nil, huma.Error401Unauthorized("Missing refresh token.")
	}
	return f.rotate(ctx, raw)
}

func (f *Feature) rotate(ctx context.Context, raw string) (*SessionResponse, error) {
	now, hash := time.Now(), pauth.HashToken(raw)
	usable := refreshtoken.And(
		refreshtoken.Or(
			refreshtoken.TokenHashEQ(hash),
			refreshtoken.And(
				refreshtoken.PreviousTokenHashEQ(hash),
				refreshtoken.UpdatedAtGT(now.Add(-refreshLeeway)),
			),
		),
		refreshtoken.RevokedAtIsNil(),
		refreshtoken.ExpiresAtGT(now),
	)
	existing, err := f.DB.RefreshToken.Query().
		Where(usable).
		WithAccount().
		Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		// Not a 401, which would sign the person out.
		return nil, huma.Error500InternalServerError("Failed to renew the session.")
	}
	if err != nil || existing.Edges.Account == nil || existing.Edges.Account.Status == account.StatusSuspended {
		return nil, huma.Error401Unauthorized("Invalid or expired refresh token.")
	}

	newPlain, newHash, err := pauth.GenerateOpaqueToken()
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to rotate token.")
	}
	// The token is checked again, since the session may have ended in between. It keeps its ID, so access tokens held by
	// the person's other tabs stay valid until they expire.
	swapped, err := f.DB.RefreshToken.Update().
		Where(refreshtoken.IDEQ(existing.ID), usable).
		SetTokenHash(newHash).
		SetPreviousTokenHash(hash).
		Save(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to rotate session.")
	}
	if swapped == 0 {
		return nil, huma.Error401Unauthorized("Invalid or expired refresh token.")
	}

	accessToken, accessExp, err := f.Tokens.IssueAccessToken(existing.AccountID, existing.ID, now)
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to sign access token.")
	}

	resp := &SessionResponse{SetCookie: f.Tokens.RefreshCookie(newPlain, existing.ExpiresAt)}
	resp.Body.AccessToken = accessToken
	resp.Body.ExpiresAt = accessExp
	resp.Body.Account = ToAccountDTO(existing.Edges.Account)
	return resp, nil
}

func (f *Feature) logout(ctx context.Context, in *LogoutInput) (*LogoutResponse, error) {
	if raw := strings.TrimSpace(in.RefreshCookie.Value); raw != "" {
		_ = f.revoke(ctx, raw)
	}
	return &LogoutResponse{SetCookie: f.Tokens.ClearRefreshCookie()}, nil
}

func (f *Feature) revoke(ctx context.Context, raw string) error {
	hash := pauth.HashToken(raw)
	return f.DB.RefreshToken.Update().
		Where(
			refreshtoken.Or(refreshtoken.TokenHashEQ(hash), refreshtoken.PreviousTokenHashEQ(hash)),
			refreshtoken.RevokedAtIsNil(),
		).
		SetRevokedAt(time.Now()).
		Exec(ctx)
}

func (f *Feature) issueSession(ctx context.Context, acc *ent.Account) (*SessionResponse, error) {
	now := time.Now()
	plainRefresh, refreshHash, err := pauth.GenerateOpaqueToken()
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to create session.")
	}
	refreshExp := now.Add(f.Tokens.RefreshTTL)

	sess, err := f.DB.RefreshToken.Create().
		SetAccountID(acc.ID).
		SetTokenHash(refreshHash).
		SetExpiresAt(refreshExp).
		Save(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to persist session.")
	}
	accessToken, accessExp, err := f.Tokens.IssueAccessToken(acc.ID, sess.ID, now)
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to sign token.")
	}
	_ = audit.By(acc.ID, "auth.session_created").On("session", sess.ID).Record(ctx, f.DB)

	resp := &SessionResponse{SetCookie: f.Tokens.RefreshCookie(plainRefresh, refreshExp)}
	resp.Body.AccessToken = accessToken
	resp.Body.ExpiresAt = accessExp
	resp.Body.Account = ToAccountDTO(acc)
	return resp, nil
}
