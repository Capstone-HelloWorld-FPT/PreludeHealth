package auth

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/refreshtoken"
)

var ErrUnauthenticated = errors.New("auth: missing, invalid or revoked session")

type ctxKey struct{}
type clientIPKey struct{}

type Principal struct {
	Account   *ent.Account
	SessionID int64
}

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

func FromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(*Principal)
	return p, ok && p != nil
}

// ClientIP returns the request's client IP if ClientIPMiddleware ran, or an empty string.
func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey{}).(string)
	return ip
}

// ClientIPMiddleware records the caller's IP in the request context for rate limiting.
func ClientIPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ""
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			ip = strings.TrimSpace(first)
		}
		if ip == "" {
			if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				ip = host
			} else {
				ip = r.RemoteAddr
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIPKey{}, ip)))
	})
}

// Authenticator is the only way a request gets a Principal, so Huma operations and plain handlers apply the same checks.
type Authenticator struct {
	DB     *ent.Client
	Tokens *TokenIssuer
}

// Authenticate checks the bearer token, that its session isn't revoked, and that its account isn't suspended.
func (a *Authenticator) Authenticate(ctx context.Context, authorization string) (*Principal, error) {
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
	return &Principal{Account: session.Edges.Account, SessionID: session.ID}, nil
}

// Middleware protects Huma operations.
func (a *Authenticator) Middleware(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		p, err := a.Authenticate(ctx.Context(), ctx.Header("Authorization"))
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
				WriteProblem(w, http.StatusInternalServerError, "Something went wrong.")
			}
		}()
		p, err := a.Authenticate(r.Context(), r.Header.Get("Authorization"))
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
		return http.StatusUnauthorized, "Authentication required."
	}
	return http.StatusInternalServerError, "Failed to check the session."
}
