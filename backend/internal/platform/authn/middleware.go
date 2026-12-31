package authn

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
	// OwesTerms is whether the account still has to accept the terms of use in force.
	OwesTerms func(ctx context.Context, acc *ent.Account) (bool, error)
}

// ErrTermsNotAccepted: they may only sign in and out, and read and accept the terms.
var ErrTermsNotAccepted = errors.New("authn: the terms of use in force aren't accepted")

// answersWithoutTerms: signing in and out, and the terms themselves.
func answersWithoutTerms(path string) bool {
	return strings.HasPrefix(path, "/api/auth/") || strings.HasPrefix(path, "/api/terms/")
}

// authenticate checks the bearer token, that its session isn't revoked, and that its account isn't suspended. With
// ErrLocked and ErrTermsNotAccepted it returns the principal too.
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
	if err := a.notice(ctx, session, isBackground); err != nil {
		return p, err
	}
	owes, err := a.OwesTerms(ctx, p.Account)
	if err == nil && owes {
		err = ErrTermsNotAccepted
	}
	return p, err
}

// Middleware protects Huma operations.
func (a *Authenticator) Middleware(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		p, err := a.authenticate(ctx.Context(), ctx.Header("Authorization"), ctx.Header(BackgroundHeader) != "")
		if errors.Is(err, ErrLocked) && ctx.Operation().Metadata[WhileLocked] == true ||
			errors.Is(err, ErrTermsNotAccepted) && answersWithoutTerms(ctx.Operation().Path) {
			err = nil
		}
		if refusal, ok := refusalFor(err); ok {
			ctx.SetHeader("Content-Type", "application/problem+json")
			ctx.SetStatus(http.StatusForbidden)
			refusal.write(ctx.BodyWriter())
			return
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
		if refusal, ok := refusalFor(err); ok {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusForbidden)
			refusal.write(w)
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

// refusal is a 403 whose code tells the page what to ask for.
type refusal struct{ code, detail string }

func refusalFor(err error) (refusal, bool) {
	switch {
	case errors.Is(err, ErrLocked):
		return refusal{"session_locked", "Màn hình đã khóa. Hãy nhập mật khẩu để tiếp tục."}, true
	case errors.Is(err, ErrTermsNotAccepted):
		return refusal{"terms_not_accepted", "Điều khoản sử dụng đã đổi. Hãy tải lại trang, đọc và đồng ý để tiếp tục."}, true
	default:
		return refusal{}, false
	}
}

func (r refusal) write(w io.Writer) {
	_ = json.NewEncoder(w).Encode(struct {
		huma.ErrorModel
		Code string `json:"code"`
	}{huma.ErrorModel{Title: http.StatusText(http.StatusForbidden), Status: http.StatusForbidden, Detail: r.detail}, r.code})
}

func failure(err error) (int, string) {
	if errors.Is(err, ErrUnauthenticated) {
		return http.StatusUnauthorized, "Bạn cần đăng nhập để tiếp tục."
	}
	return http.StatusInternalServerError, "Không kiểm tra được phiên đăng nhập. Hãy thử lại."
}
