// Package auth registers caregivers, signs people in and out, sets their passwords, and checks their email. It also signs in Prelude Studio.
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
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	DB      *ent.Client
	Tokens  *authn.TokenIssuer
	Checker *rbac.Checker
	Limiter *ratelimit.Limiter
	Mailer  *mailer.Sender
	OTPTTL  time.Duration
	Now     func() time.Time
}

func (f *Feature) RegisterPublic(grp *huma.Group) {
	huma.Register(grp, huma.Operation{
		OperationID:   "auth-register",
		Method:        http.MethodPost,
		Path:          "/register",
		Summary:       "Register a caregiver with an invitation code",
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
		Summary:       "Set a password through the link the clinic emailed",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.activate)

	huma.Register(grp, huma.Operation{
		OperationID:   "auth-confirm-email-change",
		Method:        http.MethodPost,
		Path:          "/email-changes/confirmation",
		Summary:       "Change the sign-in email with the link sent to the new address and the current password",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.confirmEmail)

	huma.Register(grp, huma.Operation{
		OperationID:   "auth-forgot-password",
		Method:        http.MethodPost,
		Path:          "/password-resets",
		Summary:       "Email a 6-digit code to choose a new password. Staff ask the administrator for a link instead",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.forgotPassword)

	huma.Register(grp, huma.Operation{
		OperationID:   "auth-reset-password",
		Method:        http.MethodPost,
		Path:          "/password-resets/confirmation",
		Summary:       "Choose a new password with the emailed code, which ends every session",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.resetPassword)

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
	rest.Add(grp, "Auth", "auth-change-password", http.MethodPut, "/auth/password", "Change the password, which ends every session", 204, f.changePassword)

	huma.Register(grp, huma.Operation{
		OperationID: "auth-me",
		Method:      http.MethodGet,
		Path:        "/auth/me",
		Summary:     "Get the currently authenticated account",
		Tags:        []string{"Auth"},
		Metadata:    map[string]any{authn.WhileLocked: true},
	}, f.me)

	rest.Add(grp, "Auth", "auth-idle-lock", http.MethodGet, "/auth/idle-lock", "After how long without input the page locks", 200, f.idleLock)

	huma.Register(grp, huma.Operation{
		OperationID:   "auth-unlock-session",
		Method:        http.MethodPost,
		Path:          "/auth/session/unlock",
		Summary:       "Open a session that locked while idle, with the password",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
		Metadata:      map[string]any{authn.WhileLocked: true},
	}, f.unlock)

	huma.Register(grp, huma.Operation{
		OperationID:   "studio-authorize",
		Method:        http.MethodPost,
		Path:          "/auth/studio/authorizations",
		Summary:       "Approve Prelude Studio on this computer",
		Tags:          []string{"Studio"},
		DefaultStatus: http.StatusCreated,
	}, f.authorizeStudio)
}
