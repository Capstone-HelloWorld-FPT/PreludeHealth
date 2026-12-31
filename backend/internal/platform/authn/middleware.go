package authn

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/refreshtoken"
	"preludehealth/backend/internal/platform/rbac"
)

var ErrUnauthenticated = errors.New("authn: missing, invalid or revoked session")

type ctxKey struct{}

type Principal struct {
	Account   *ent.Account
	SessionID int64
}

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(rbac.WithActing(ctx, p.Account.ID), ctxKey{}, p)
}

func FromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(*Principal)
	return p, ok && p != nil
}

// Authenticator is the only way a request gets a Principal, so Huma operations and plain handlers apply the same checks.
type Authenticator struct {
	DB      *ent.Client
	Tokens  *TokenIssuer
	Checker *rbac.Checker
	// IdleMinutes is how long a staff member may do nothing before their session locks.
	IdleMinutes func(ctx context.Context) (int, error)
}

// authenticate checks the bearer token, that its session isn't revoked, and that its account isn't suspended. With
// ErrLocked it returns the principal too.
func (a *Authenticator) authenticate(ctx context.Context, authorization string, isBackground bool) (*Principal, error) {
	token, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok {
		return nil, ErrUnauthenticated
	}
	claims, err := a.Tokens.ParseAccessToken(strings.TrimSpace(token))
	if err != nil {
		return nil, ErrUnauthenticated
	}

	session, err := a.DB.RefreshToken.Query().
		Where(
			refreshtoken.IDEQ(claims.SessionID),
			refreshtoken.AccountIDEQ(claims.AccountID),
			refreshtoken.RevokedAtIsNil(),
			refreshtoken.ExpiresAtGT(time.Now()),
		).
		WithAccount().
		Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	if session.Edges.Account == nil || session.Edges.Account.Status == account.StatusSuspended {
		return nil, ErrUnauthenticated
	}
	p := &Principal{Account: session.Edges.Account, SessionID: session.ID}
	return p, a.notice(ctx, session, isBackground)
}

// Middleware protects Huma operations.
func (a *Authenticator) Middleware(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		p, err := a.authenticate(ctx.Context(), ctx.Header("Authorization"), ctx.Header(BackgroundHeader) != "")
		if errors.Is(err, ErrLocked) {
			if ctx.Operation().Metadata[WhileLocked] != true {
				ctx.SetHeader("Content-Type", "application/problem+json")
				ctx.SetStatus(http.StatusForbidden)
				writeLocked(ctx.BodyWriter())
				return
			}
			err = nil
		}
		if err != nil {
			status, message := failure(err)
			_ = huma.WriteErr(api, ctx, status, message)
			return
		}
		next(huma.WithContext(ctx, WithPrincipal(ctx.Context(), p)))
	}
}

// Handler protects plain net/http handlers, such as streams and images, and recovers from panics.
func (a *Authenticator) Handler(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.ErrorContext(r.Context(), "panic in http handler", "panic", rec, "path", r.URL.Path)
				WriteProblem(w, http.StatusInternalServerError, "Đã xảy ra lỗi.")
			}
		}()
		p, err := a.authenticate(r.Context(), r.Header.Get("Authorization"), r.Header.Get(BackgroundHeader) != "")
		if errors.Is(err, ErrLocked) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusForbidden)
			writeLocked(w)
			return
		}
		if err != nil {
			status, message := failure(err)
			WriteProblem(w, status, message)
			return
		}
		next(w, r.WithContext(WithPrincipal(r.Context(), p)))
	}
}

func failure(err error) (int, string) {
	if errors.Is(err, ErrUnauthenticated) {
		return http.StatusUnauthorized, "Bạn cần đăng nhập để tiếp tục."
	}
	return http.StatusInternalServerError, "Không kiểm tra được phiên đăng nhập. Hãy thử lại."
}
