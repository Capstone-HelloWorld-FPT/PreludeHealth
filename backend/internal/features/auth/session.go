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
	"preludehealth/backend/internal/platform/settings"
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

// sessionLength is shorter for staff, who share computers and see many patients.
func (f *Feature) sessionLength(ctx context.Context, acc *ent.Account) (time.Duration, error) {
	isStaff, err := f.Checker.IsStaff(ctx, acc)
	if err != nil {
		return 0, err
	}
	if isStaff {
		hours, err := settings.Number(ctx, f.DB, "staff_session_hours")
		return time.Duration(hours) * time.Hour, err
	}
	days, err := settings.Number(ctx, f.DB, "client_session_days")
	return time.Duration(days) * 24 * time.Hour, err
}

// issueSession: Prelude Studio has nowhere to type the password again, so its sessions never lock.
func (f *Feature) issueSession(ctx context.Context, acc *ent.Account, locksWhenIdle bool) (*SessionResponse, error) {
	now := time.Now()
	plainRefresh, refreshHash, err := authn.GenerateOpaqueToken()
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tạo được phiên đăng nhập. Hãy thử lại.")
	}
	length, err := f.sessionLength(ctx, acc)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tạo được phiên đăng nhập. Hãy thử lại.")
	}
	refreshExp := now.Add(length)

	create := f.DB.RefreshToken.Create().
		SetAccountID(acc.ID).
		SetTokenHash(refreshHash).
		SetExpiresAt(refreshExp)
	if locksWhenIdle {
		create.SetLastActiveAt(now)
	}
	sess, err := create.Save(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không lưu được phiên đăng nhập. Hãy thử lại.")
	}
	accessToken, accessExp, err := f.Tokens.IssueAccessToken(acc.ID, sess.ID, now)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không ký được mã truy cập. Hãy thử lại.")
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
		return nil, huma.Error401Unauthorized("Thiếu mã làm mới phiên đăng nhập.")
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
		return nil, huma.Error500InternalServerError("Không gia hạn được phiên đăng nhập. Hãy thử lại.")
	}
	if err != nil || existing.Edges.Account == nil || existing.Edges.Account.Status == account.StatusSuspended {
		return nil, huma.Error401Unauthorized("Mã làm mới không hợp lệ hoặc đã hết hạn.")
	}

	// Whoever became staff since signing in, or whose clinic shortened the sessions, doesn't keep the longer one.
	length, err := f.sessionLength(ctx, existing.Edges.Account)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không gia hạn được phiên đăng nhập. Hãy thử lại.")
	}
	expiresAt := existing.ExpiresAt
	if end := existing.CreatedAt.Add(length); end.Before(expiresAt) {
		expiresAt = end
	}
	if !expiresAt.After(now) {
		return nil, huma.Error401Unauthorized("Mã làm mới không hợp lệ hoặc đã hết hạn.")
	}

	newPlain, newHash, err := authn.GenerateOpaqueToken()
	if err != nil {
		return nil, huma.Error500InternalServerError("Không đổi được mã làm mới. Hãy thử lại.")
	}
	// The token is checked again, since the session may have ended in between. It keeps its ID, so access tokens held by
	// the person's other tabs stay valid until they expire.
	swapped, err := f.DB.RefreshToken.Update().
		Where(refreshtoken.IDEQ(existing.ID), usable).
		SetTokenHash(newHash).
		SetPreviousTokenHash(hash).
		SetExpiresAt(expiresAt).
		Save(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không cập nhật được phiên đăng nhập. Hãy thử lại.")
	}
	if swapped == 0 {
		return nil, huma.Error401Unauthorized("Mã làm mới không hợp lệ hoặc đã hết hạn.")
	}

	accessToken, accessExp, err := f.Tokens.IssueAccessToken(existing.AccountID, existing.ID, now)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không ký được mã truy cập. Hãy thử lại.")
	}

	resp := &SessionResponse{SetCookie: f.Tokens.RefreshCookie(newPlain, expiresAt)}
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
