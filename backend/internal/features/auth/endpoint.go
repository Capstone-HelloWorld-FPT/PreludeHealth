package auth

import (
	"context"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	pauth "preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/rbac"
)

type AccountDTO struct {
	ID              int64      `json:"id"`
	FirstName       string     `json:"first_name"`
	MiddleName      *string    `json:"middle_name,omitempty"`
	LastName        string     `json:"last_name"`
	FullName        string     `json:"full_name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
	BiologicalSex   *string    `json:"biological_sex,omitempty"`
	DateOfBirth     *string    `json:"date_of_birth,omitempty" format:"date"`
	AvatarURL       *string    `json:"avatar_url,omitempty"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
}

func FullName(a *ent.Account) string {
	names := []string{a.FirstName, a.LastName}
	if a.MiddleName != nil {
		names = []string{a.FirstName, *a.MiddleName, a.LastName}
	}
	return strings.Join(names, " ")
}

func ToAccountDTO(a *ent.Account) AccountDTO {
	var sex *string
	if a.BiologicalSex != nil {
		s := string(*a.BiologicalSex)
		sex = &s
	}
	var avatarURL *string
	if a.AvatarPath != nil && *a.AvatarPath != "" {
		version, _, _ := strings.Cut(path.Base(*a.AvatarPath), ".")
		u := "/api/profile/avatar?v=" + version
		avatarURL = &u
	}
	var dateOfBirth *string
	if a.DateOfBirth != nil {
		date := a.DateOfBirth.Format(time.DateOnly)
		dateOfBirth = &date
	}
	return AccountDTO{
		ID:              a.ID,
		FirstName:       a.FirstName,
		MiddleName:      a.MiddleName,
		LastName:        a.LastName,
		FullName:        FullName(a),
		Email:           a.Email,
		EmailVerifiedAt: a.EmailVerifiedAt,
		BiologicalSex:   sex,
		DateOfBirth:     dateOfBirth,
		AvatarURL:       avatarURL,
		Status:          string(a.Status),
		CreatedAt:       a.CreatedAt,
	}
}

// ParseDateOfBirth reads the body's date_of_birth.
func ParseDateOfBirth(value string) (time.Time, error) {
	date, err := time.Parse(time.DateOnly, value)
	if err != nil || !date.Before(time.Now()) {
		return time.Time{}, huma.Error422UnprocessableEntity("Date of birth must be in the past.",
			&huma.ErrorDetail{Location: "body.date_of_birth", Message: "must be a date in the past"})
	}
	return date, nil
}

type MeResponse struct {
	Body struct {
		Account AccountDTO `json:"account"`
	}
}

type Feature struct {
	DB      *ent.Client
	Tokens  *pauth.TokenIssuer
	Checker *rbac.Checker
	Limiter *pauth.RateLimiter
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
		OperationID:   "auth-resend-otp",
		Method:        http.MethodPost,
		Path:          "/verify-email/resend",
		Summary:       "Resend a 6-digit email verification OTP",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}, f.resendOTP)

	f.registerStudio(grp)
}

func (f *Feature) RegisterAuthed(grp *huma.Group) {
	huma.Register(grp, huma.Operation{
		OperationID: "auth-me",
		Method:      http.MethodGet,
		Path:        "/auth/me",
		Summary:     "Get the currently authenticated account",
		Tags:        []string{"Auth"},
	}, func(ctx context.Context, _ *struct{}) (*MeResponse, error) {
		p, _ := pauth.FromContext(ctx)
		resp := &MeResponse{}
		resp.Body.Account = ToAccountDTO(p.Account)
		return resp, nil
	})

	f.registerStudioAuthorizations(grp)
}

func (f *Feature) allowAuth(ctx context.Context, action, email string, perTarget, perIP int) bool {
	ip := pauth.ClientIP(ctx)
	if ip != "" && !f.Limiter.Allow(action+":ip:"+ip, perIP, time.Minute) {
		return false
	}
	return f.Limiter.Allow(action+":"+ip+":"+email, perTarget, time.Minute)
}
