package auth

import (
	"context"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/refreshtoken"
	"preludehealth/backend/ent/verificationcode"
	"preludehealth/backend/internal/platform/audit"
	pauth "preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/rbac"
)

const (
	maxFailedLogins    = 5
	lockDuration       = 15 * time.Minute
	maxOTPAttempts     = 3
	purposeEmailVerify = "email_verification"
)

type AccountDTO struct {
	ID                  int64      `json:"id"`
	FirstName           string     `json:"first_name"`
	MiddleName          *string    `json:"middle_name,omitempty"`
	LastName            string     `json:"last_name"`
	FullName            string     `json:"full_name"`
	Email               string     `json:"email"`
	EmailVerifiedAt     *time.Time `json:"email_verified_at,omitempty"`
	BiologicalSex       *string    `json:"biological_sex,omitempty"`
	DateOfBirth         *string    `json:"date_of_birth,omitempty" format:"date"`
	AvatarURL           *string    `json:"avatar_url,omitempty"`
	Status              string     `json:"status"`
	HasCompletedProfile bool       `json:"has_completed_profile"`
	CreatedAt           time.Time  `json:"created_at"`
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
		ID:                  a.ID,
		FirstName:           a.FirstName,
		MiddleName:          a.MiddleName,
		LastName:            a.LastName,
		FullName:            FullName(a),
		Email:               a.Email,
		EmailVerifiedAt:     a.EmailVerifiedAt,
		BiologicalSex:       sex,
		DateOfBirth:         dateOfBirth,
		AvatarURL:           avatarURL,
		Status:              string(a.Status),
		HasCompletedProfile: a.BiologicalSex != nil && a.DateOfBirth != nil,
		CreatedAt:           a.CreatedAt,
	}
}

type RegisterInput struct {
	Body struct {
		FirstName  string  `json:"first_name" minLength:"1" maxLength:"100"`
		MiddleName *string `json:"middle_name,omitempty" maxLength:"100"`
		LastName   string  `json:"last_name" minLength:"1" maxLength:"100"`
		Email      string  `json:"email" format:"email"`
		Password   string  `json:"password" minLength:"8" maxLength:"128"`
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
	RefreshCookie http.Cookie `cookie:"prelude_refresh_token"`
	Body          *struct {
		RefreshToken string `json:"refresh_token,omitempty"`
	}
}

type LogoutInput struct {
	RefreshCookie http.Cookie `cookie:"prelude_refresh_token"`
}

type LogoutResponse struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

type VerifyEmailInput struct {
	Body struct {
		Email string `json:"email" format:"email"`
		Code  string `json:"code" minLength:"6" maxLength:"6"`
	}
}

type ResendOTPInput struct {
	Body struct {
		Email string `json:"email" format:"email"`
	}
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

func (f *Feature) register(ctx context.Context, in *RegisterInput) (*SessionResponse, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.Limiter.Allow("register:"+email, 5, time.Minute) {
		return nil, huma.Error429TooManyRequests("Too many registration attempts.")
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
			SetNillableMiddleName(in.Body.MiddleName).
			SetLastName(strings.TrimSpace(in.Body.LastName)).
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
	if !f.Limiter.Allow("login:"+email, 15, time.Minute) {
		return nil, huma.Error429TooManyRequests("Too many sign-in attempts.")
	}

	invalidErr := huma.Error401Unauthorized("Invalid credentials.")
	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email)).Only(ctx)
	if err != nil {
		return nil, invalidErr
	}

	now := time.Now()
	if acc.Status == account.StatusSuspended || (acc.LockedUntil != nil && acc.LockedUntil.After(now)) {
		_ = audit.By(acc.ID, "auth.login_blocked").Denied().Record(ctx, f.DB)
		return nil, invalidErr
	}

	valid, err := pauth.VerifyPassword(in.Body.Password, acc.Password)
	if err != nil || !valid {
		attempts := acc.FailedLoginCount + 1
		upd := f.DB.Account.UpdateOneID(acc.ID).AddFailedLoginCount(1)
		if attempts >= maxFailedLogins {
			upd.SetLockedUntil(now.Add(lockDuration))
		}
		_ = upd.Exec(ctx)
		_ = audit.By(acc.ID, "auth.login_failed").Denied().Record(ctx, f.DB)
		return nil, invalidErr
	}

	acc, err = f.DB.Account.UpdateOneID(acc.ID).SetFailedLoginCount(0).ClearLockedUntil().Save(ctx)
	if err != nil {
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
	now := time.Now()
	existing, err := f.DB.RefreshToken.Query().
		Where(
			refreshtoken.TokenHashEQ(pauth.HashToken(raw)),
			refreshtoken.RevokedAtIsNil(),
			refreshtoken.ExpiresAtGT(now),
		).
		WithAccount().
		Only(ctx)
	if err != nil || existing.Edges.Account == nil || existing.Edges.Account.Status == account.StatusSuspended {
		return nil, huma.Error401Unauthorized("Invalid or expired refresh token.")
	}

	newPlain, newHash, err := pauth.GenerateOpaqueToken()
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to rotate token.")
	}
	// Two requests may swap the same token at once; the condition on the old hash lets only one of them through. The
	// session keeps its ID, so access tokens held by the person's other tabs stay valid until they expire.
	swapped, err := f.DB.RefreshToken.Update().
		Where(
			refreshtoken.IDEQ(existing.ID),
			refreshtoken.TokenHashEQ(existing.TokenHash),
			refreshtoken.RevokedAtIsNil(),
		).
		SetTokenHash(newHash).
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
	return f.DB.RefreshToken.Update().
		Where(refreshtoken.TokenHashEQ(pauth.HashToken(raw)), refreshtoken.RevokedAtIsNil()).
		SetRevokedAt(time.Now()).
		Exec(ctx)
}

func (f *Feature) verifyEmail(ctx context.Context, in *VerifyEmailInput) (*struct{}, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.Limiter.Allow("verify:"+email, 6, time.Minute) {
		return nil, huma.Error429TooManyRequests("Too many verification attempts.")
	}

	invalidErr := huma.Error422UnprocessableEntity("Invalid or expired verification code.")
	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email)).Only(ctx)
	if err != nil {
		return nil, invalidErr
	}
	if acc.EmailVerifiedAt != nil {
		return nil, nil
	}

	now := time.Now()
	vc, err := f.DB.VerificationCode.Query().
		Where(
			verificationcode.AccountIDEQ(acc.ID),
			verificationcode.PurposeEQ(purposeEmailVerify),
			verificationcode.ConsumedAtIsNil(),
			verificationcode.ExpiresAtGT(now),
		).
		Order(ent.Desc(verificationcode.FieldID)).
		First(ctx)
	if err != nil || vc.Attempts >= maxOTPAttempts {
		return nil, invalidErr
	}

	if vc.CodeHash != pauth.HashToken(strings.TrimSpace(in.Body.Code)) {
		_ = f.DB.VerificationCode.UpdateOneID(vc.ID).AddAttempts(1).Exec(ctx)
		return nil, invalidErr
	}

	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		if err := tx.VerificationCode.UpdateOneID(vc.ID).SetConsumedAt(now).Exec(ctx); err != nil {
			return err
		}
		if err := tx.Account.UpdateOneID(acc.ID).SetEmailVerifiedAt(now).Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "account.email_verified").On("account", acc.ID).Record(ctx, tx.Client())
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to verify email.")
	}
	return nil, nil
}

func (f *Feature) resendOTP(ctx context.Context, in *ResendOTPInput) (*struct{}, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !f.Limiter.Allow("resend:"+email, 3, time.Minute) {
		return nil, huma.Error429TooManyRequests("Please wait before requesting another code.")
	}

	acc, err := f.DB.Account.Query().Where(account.EmailEQ(email)).Only(ctx)
	if err != nil || acc.EmailVerifiedAt != nil {
		// Return 204 even when unknown/verified to avoid email enumeration.
		return nil, nil
	}

	otpPlain, otpHash, err := pauth.GenerateOTP()
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to generate OTP.")
	}

	now := time.Now()
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		if err := tx.VerificationCode.Update().
			Where(
				verificationcode.AccountIDEQ(acc.ID),
				verificationcode.PurposeEQ(purposeEmailVerify),
				verificationcode.ConsumedAtIsNil(),
			).
			SetConsumedAt(now).
			Exec(ctx); err != nil {
			return err
		}
		return tx.VerificationCode.Create().
			SetAccountID(acc.ID).
			SetPurpose(purposeEmailVerify).
			SetCodeHash(otpHash).
			SetExpiresAt(now.Add(f.OTPTTL)).
			Exec(ctx)
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to issue OTP.")
	}
	if f.Mailer != nil {
		// The person can ask for another code, so a failed email doesn't fail the request.
		if err := f.Mailer.SendVerificationOTP(ctx, acc.Email, otpPlain, f.OTPTTL); err != nil {
			slog.ErrorContext(ctx, "verification email failed", "account_id", acc.ID, "err", err)
		}
	}
	return nil, nil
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
