package api_test

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/features/shifts"
	"preludehealth/backend/internal/platform/care"
)

// fakes stands in for the parts that aren't built. As in a new clinic, nobody agreed to anything and no exercise suits
// anybody, until a test says so.
type fakes struct {
	CaregiverGroups map[care.Group][]int64
	AppUsers        []uuid.UUID
	SigningCodes    map[uuid.UUID]string
	DecisionMaker   care.DecisionMaker
	Fits            map[uuid.UUID]care.ExerciseFit
	UsableFiles     []uuid.UUID
	Purposes        map[uuid.UUID][]care.Purpose
	Links           map[int64][]care.CaregiverLink
	AIModel         string
	AIAnswer        func(context.Context, care.SuggestionRequest) ([]care.SuggestedExercise, error)
	AIRequests      []care.SuggestionRequest
}

func (f *fakes) ports() care.Ports {
	return care.Ports{
		Caregivers: fakeCaregivers{f}, Consents: fakeConsents{f}, DecisionMakers: fakeDecisionMakers{f},
		ExerciseFits: fakeExerciseFits{f}, Files: fakeFiles{f}, Shifts: shifts.Calendar{},
		DaysOff: care.WeeklyDaysOff{}, Suggester: fakeSuggester{f},
	}
}

type (
	fakeCaregivers     struct{ *fakes }
	fakeConsents       struct{ *fakes }
	fakeDecisionMakers struct{ *fakes }
	fakeExerciseFits   struct{ *fakes }
	fakeFiles          struct{ *fakes }
	fakeSuggester      struct{ *fakes }
)

func (f fakeCaregivers) WhoMaySee(_ context.Context, _ *ent.Client, id uuid.UUID, group care.Group) ([]int64, error) {
	seeing := slices.Clone(f.CaregiverGroups[group])
	for accountID, links := range f.Links {
		if slices.ContainsFunc(links, func(link care.CaregiverLink) bool { return link.PatientID == id && link.Opens(group) }) {
			seeing = append(seeing, accountID)
		}
	}
	return seeing, nil
}

func (f fakeCaregivers) LinksOf(_ context.Context, _ *ent.Client, accountID int64) ([]care.CaregiverLink, error) {
	return f.Links[accountID], nil
}

func (f fakeCaregivers) LinkedTo(_ context.Context, _ *ent.Client, id uuid.UUID) ([]int64, error) {
	var linked []int64
	for accountID, links := range f.Links {
		if slices.ContainsFunc(links, func(link care.CaregiverLink) bool { return link.PatientID == id }) {
			linked = append(linked, accountID)
		}
	}
	return linked, nil
}

func (f *fakes) link(accountID int64, patientID uuid.UUID, groups ...care.Group) {
	if f.Links == nil {
		f.Links = make(map[int64][]care.CaregiverLink)
	}
	f.Links[accountID] = append(f.Links[accountID], care.CaregiverLink{PatientID: patientID, Groups: groups})
}

func (f fakeConsents) UsesApp(_ context.Context, _ *ent.Client, id uuid.UUID) (bool, error) {
	return slices.Contains(f.AppUsers, id), nil
}

func (f fakeConsents) SendSigningCode(context.Context, *ent.Client, uuid.UUID, care.Signing) error {
	return nil
}

func (f fakeConsents) UseSigningCode(_ context.Context, _ *ent.Client, id uuid.UUID, _ care.Signing, code string) (bool, error) {
	return code != "" && f.SigningCodes[id] == code, nil
}

func (f fakeConsents) Agrees(_ context.Context, _ *ent.Client, id uuid.UUID, purpose care.Purpose) (bool, error) {
	return slices.Contains(f.Purposes[id], purpose), nil
}

func (f fakeDecisionMakers) For(context.Context, *ent.Client, uuid.UUID) (care.DecisionMaker, error) {
	if f.DecisionMaker.Kind == "" {
		return care.DecisionMaker{Kind: care.PatientDecides}, nil
	}
	return f.DecisionMaker, nil
}

func (f fakeExerciseFits) For(context.Context, *ent.Client, uuid.UUID) (map[uuid.UUID]care.ExerciseFit, error) {
	return f.Fits, nil
}

func (f fakeFiles) IsUsable(_ context.Context, _ *ent.Client, id uuid.UUID, _ string, _ int64) (bool, error) {
	return slices.Contains(f.UsableFiles, id), nil
}

func (f fakeSuggester) Model() string { return f.AIModel }

func (f fakeSuggester) Suggest(ctx context.Context, request care.SuggestionRequest) ([]care.SuggestedExercise, error) {
	f.AIRequests = append(f.AIRequests, request)
	if f.AIAnswer == nil {
		return nil, nil
	}
	return f.AIAnswer(ctx, request)
}
