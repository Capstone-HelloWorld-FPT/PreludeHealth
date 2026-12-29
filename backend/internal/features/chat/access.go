package chat

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

const (
	aiOff      = "ai_off"
	notAllowed = "not_allowed"
)

type AskedPatientDTO struct {
	ID          uuid.UUID `json:"id"`
	FullName    string    `json:"full_name"`
	MayAskAbout bool      `json:"may_ask_about"`
	Reason      *string   `json:"reason" enum:"not_agreed,not_shared"`
	Groups      []string  `json:"groups" enum:"schedule,roadmap,progress,record,ask_ai"`
}

type AvailabilityDTO struct {
	MayAsk   bool              `json:"may_ask"`
	Reason   *string           `json:"reason" enum:"ai_off,not_agreed,not_allowed"`
	Patients []AskedPatientDTO `json:"patients"`
}

type availabilityInput struct {
	As string `query:"as" enum:"work,personal"`
}

func (f *Feature) RegisterAPI(grp *huma.Group) {
	rest.Add(grp, "Chat", "chat-availability", http.MethodGet, "/chat/availability", "Say whether the caller may ask the assistant", 200, f.availability)
}

func (f *Feature) availability(ctx context.Context, acc *ent.Account, in *availabilityInput) (*rest.Body[AvailabilityDTO], error) {
	asker, err := f.Clinic.AskerOf(ctx, acc, care.Audience(in.As))
	if err != nil {
		return nil, err
	}
	refusal, err := f.whyNotAsk(ctx, asker)
	if err != nil {
		return nil, err
	}

	out := AvailabilityDTO{MayAsk: refusal == "", Reason: textOrNil(refusal), Patients: []AskedPatientDTO{}}
	for _, about := range asker.About {
		why := f.Clinic.WhyNotAbout(ctx, about)
		groups := []string{}
		for _, group := range about.Groups {
			groups = append(groups, string(group))
		}
		out.Patients = append(out.Patients, AskedPatientDTO{
			ID: about.Patient.ID, FullName: care.PatientName(about.Patient), MayAskAbout: why == "",
			Reason: textOrNil(string(why)), Groups: groups,
		})
	}
	return rest.OK(out)
}

func (f *Feature) whyNotAsk(ctx context.Context, asker care.Asker) (string, error) {
	err := f.Checker.RequireAny(ctx, asker.Account, rbac.GuidelinesAsk)
	if errors.Is(err, rbac.ErrForbidden) {
		return notAllowed, nil
	}
	if err != nil {
		return "", err
	}
	if f.Model == nil {
		return aiOff, nil
	}
	if !f.Clinic.MayAskGenerally(ctx, asker) {
		return string(care.NotAgreed), nil
	}
	return "", nil
}

func textOrNil(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}
