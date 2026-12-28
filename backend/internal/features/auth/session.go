package auth

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/refreshtoken"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
)

// refreshLeeway is how long a swapped refresh token still works. A page that is reloaded while it renews its session
// never gets the new cookie, and would be signed out.
const refreshLeeway = 30 * time.Second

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

func (f *Feature) issueSession(ctx context.Context, acc *ent.Account) (*SessionResponse, error) {
	now := time.Now()
	plainRefresh, refreshHash, err := authn.GenerateOpaqueToken()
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
	now, hash := time.Now(), authn.HashToken(raw)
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

	newPlain, newHash, err := authn.GenerateOpaqueToken()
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
	hash := authn.HashToken(raw)
	return f.DB.RefreshToken.Update().
		Where(
			refreshtoken.Or(refreshtoken.TokenHashEQ(hash), refreshtoken.PreviousTokenHashEQ(hash)),
			refreshtoken.RevokedAtIsNil(),
		).
		SetRevokedAt(time.Now()).
		Exec(ctx)
}
