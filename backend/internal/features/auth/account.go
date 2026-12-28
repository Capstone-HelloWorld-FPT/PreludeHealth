package auth

import (
	"context"
	"path"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/authn"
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

func (f *Feature) me(ctx context.Context, _ *struct{}) (*MeResponse, error) {
	p, _ := authn.FromContext(ctx)
	resp := &MeResponse{}
	resp.Body.Account = ToAccountDTO(p.Account)
	return resp, nil
}
