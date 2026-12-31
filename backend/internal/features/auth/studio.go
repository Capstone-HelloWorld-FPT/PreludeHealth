package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/studioauthorization"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/rbac"
)

// Prelude Studio signs in through the browser (the authorization code flow for native apps, RFC 8252): the signed-in
// person approves at /studio/authorize, the browser hands a one-time code to the Studio on 127.0.0.1, and the Studio
// trades it, with the PKCE verifier only it knows, for tokens.

// The Studio is already waiting for the code.
const studioCodeTTL = time.Minute

type StudioAuthorizationInput struct {
	Body struct {
		CodeChallenge string `json:"code_challenge" pattern:"^[A-Za-z0-9_-]{43}$" doc:"The base64url SHA-256 of the Studio's verifier"`
	}
}

type StudioAuthorizationResponse struct {
	Body struct {
		Code string `json:"code"`
	}
}

type StudioSessionInput struct {
	Body struct {
		Code         string `json:"code" minLength:"1" maxLength:"128"`
		CodeVerifier string `json:"code_verifier" minLength:"43" maxLength:"128"`
	}
}

type StudioRefreshInput struct {
	Body struct {
		RefreshToken string `json:"refresh_token" minLength:"1" maxLength:"128"`
	}
}

// StudioSessionResponse has the refresh token in its body: the Studio has no cookies.
type StudioSessionResponse struct {
	Body struct {
		User         AccountDTO `json:"user"`
		AccessToken  string     `json:"access_token"`
		ExpiresIn    int64      `json:"expires_in" doc:"In seconds"`
		RefreshToken string     `json:"refresh_token"`
	}
}

func (f *Feature) authorizeStudio(ctx context.Context, in *StudioAuthorizationInput) (*StudioAuthorizationResponse, error) {
	failed := huma.Error500InternalServerError("Không cấp quyền cho Prelude Studio được. Hãy thử lại.")
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.GuidelinesView); errors.Is(err, rbac.ErrForbidden) {
		return nil, huma.Error403Forbidden("Bạn không có quyền xem hướng dẫn chuyên môn.")
	} else if err != nil {
		return nil, failed
	}

	now := time.Now()
	if _, err := f.DB.StudioAuthorization.Delete().Where(studioauthorization.ExpiresAtLT(now)).Exec(ctx); err != nil {
		return nil, failed
	}
	code, hash, err := authn.GenerateOpaqueToken()
	if err != nil {
		return nil, failed
	}
	if err := f.DB.StudioAuthorization.Create().
		SetAccountID(p.Account.ID).
		SetCodeHash(hash).
		SetCodeChallenge(in.Body.CodeChallenge).
		SetExpiresAt(now.Add(studioCodeTTL)).
		Exec(ctx); err != nil {
		return nil, failed
	}
	resp := &StudioAuthorizationResponse{}
	resp.Body.Code = code
	return resp, nil
}

// studioSession spends the code even when the verifier is wrong, so that it can't be guessed at.
func (f *Feature) studioSession(ctx context.Context, in *StudioSessionInput) (*StudioSessionResponse, error) {
	refused := huma.Error401Unauthorized("Mã không hợp lệ hoặc đã hết hạn.")
	failed := huma.Error500InternalServerError("Không đăng nhập được. Hãy thử lại.")
	pending, err := f.DB.StudioAuthorization.Query().
		Where(studioauthorization.CodeHashEQ(authn.HashToken(in.Body.Code))).
		WithAccount().
		Only(ctx)
	if ent.IsNotFound(err) {
		return nil, refused
	}
	if err != nil {
		return nil, failed
	}
	// Two requests may send the same code at once: only the one that deletes it goes on.
	spent, err := f.DB.StudioAuthorization.Delete().Where(studioauthorization.IDEQ(pending.ID)).Exec(ctx)
	if err != nil {
		return nil, failed
	}

	sum := sha256.Sum256([]byte(in.Body.CodeVerifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if spent == 0 || !pending.ExpiresAt.After(time.Now()) ||
		subtle.ConstantTimeCompare([]byte(challenge), []byte(pending.CodeChallenge)) != 1 ||
		pending.Edges.Account.Status == account.StatusSuspended {
		return nil, refused
	}
	return studioResponse(f.issueSession(ctx, pending.Edges.Account, false))
}

func (f *Feature) studioRefresh(ctx context.Context, in *StudioRefreshInput) (*StudioSessionResponse, error) {
	return studioResponse(f.rotate(ctx, in.Body.RefreshToken))
}

func (f *Feature) studioLogout(ctx context.Context, in *StudioRefreshInput) (*struct{}, error) {
	if err := f.revoke(ctx, in.Body.RefreshToken); err != nil {
		return nil, huma.Error500InternalServerError("Không đăng xuất được. Hãy thử lại.")
	}
	return nil, nil
}

func studioResponse(session *SessionResponse, err error) (*StudioSessionResponse, error) {
	if err != nil {
		return nil, err
	}
	resp := &StudioSessionResponse{}
	resp.Body.User = session.Body.Account
	resp.Body.AccessToken = session.Body.AccessToken
	resp.Body.ExpiresIn = int64(time.Until(session.Body.ExpiresAt).Seconds())
	resp.Body.RefreshToken = session.SetCookie.Value
	return resp, nil
}
