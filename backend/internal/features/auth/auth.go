// Package auth registers people, signs them in and out, and checks their email. It also signs in Prelude Studio.
package auth

import (
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/ratelimit"
	"preludehealth/backend/internal/platform/rbac"
)

type Feature struct {
	DB      *ent.Client
	Tokens  *authn.TokenIssuer
	Checker *rbac.Checker
	Limiter *ratelimit.Limiter
	Mailer  *mailer.Sender
	OTPTTL  time.Duration
}

func (f *Feature) RegisterPublic(grp *huma.Group) {
	huma.Register(grp, huma.Operation{
		OperationID:   "auth-register",
		Method:        http.MethodPost,
		Path:          "/register",
		Summary:       "Register an account with email and password",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusCreated,
	}, f.register)

	huma.Register(grp, huma.Operation{
		OperationID: "auth-create-session",
		Method:      http.MethodPost,
		Path:        "/session",
		Summary:     "Sign in with email and password",
		Tags:        []string{"Auth"},
	}, f.login)

	huma.Register(grp, huma.Operation{
		OperationID: "auth-refresh-session",
		Method:      http.MethodPost,
		Path:        "/session/tokens",
		Summary:     "Rotate refresh token and issue a new access token",
		Tags:        []string{"Auth"},
	}, f.refresh)

	huma.Register(grp, huma.Operation{
		OperationID:   "auth-destroy-session",
		Method:        http.MethodDelete,
		Path:          "/session",
		Summary:       "Sign out and revoke the current session",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.logout)

	huma.Register(grp, huma.Operation{
		OperationID:   "auth-verify-email",
		Method:        http.MethodPost,
		Path:          "/verify-email",
		Summary:       "Verify an email address using a 6-digit OTP",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.verifyEmail)

	huma.Register(grp, huma.Operation{
		OperationID:   "auth-activate",
		Method:        http.MethodPost,
		Path:          "/activation",
		Summary:       "Set the first password of an account the clinic created",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.activate)

	huma.Register(grp, huma.Operation{
		OperationID:   "auth-resend-otp",
		Method:        http.MethodPost,
		Path:          "/verify-email/resend",
		Summary:       "Resend a 6-digit email verification OTP",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.resendOTP)

	huma.Register(grp, huma.Operation{
		OperationID: "studio-create-session",
		Method:      http.MethodPost,
		Path:        "/studio/session",
		Summary:     "Trade a one-time code for Prelude Studio's session",
		Tags:        []string{"Studio"},
	}, f.studioSession)

	huma.Register(grp, huma.Operation{
		OperationID: "studio-refresh-session",
		Method:      http.MethodPost,
		Path:        "/studio/refresh",
		Summary:     "Rotate Prelude Studio's refresh token",
		Tags:        []string{"Studio"},
	}, f.studioRefresh)

	huma.Register(grp, huma.Operation{
		OperationID:   "studio-destroy-session",
		Method:        http.MethodPost,
		Path:          "/studio/logout",
		Summary:       "Sign Prelude Studio out",
		Tags:          []string{"Studio"},
		DefaultStatus: http.StatusNoContent,
	}, f.studioLogout)
}

func (f *Feature) RegisterAuthed(grp *huma.Group) {
	huma.Register(grp, huma.Operation{
		OperationID: "auth-me",
		Method:      http.MethodGet,
		Path:        "/auth/me",
		Summary:     "Get the currently authenticated account",
		Tags:        []string{"Auth"},
	}, f.me)

	huma.Register(grp, huma.Operation{
		OperationID:   "studio-authorize",
		Method:        http.MethodPost,
		Path:          "/auth/studio/authorizations",
		Summary:       "Approve Prelude Studio on this computer",
		Tags:          []string{"Studio"},
		DefaultStatus: http.StatusCreated,
	}, f.authorizeStudio)
}
