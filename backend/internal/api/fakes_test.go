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
}

func (f *fakes) ports() care.Ports {
	return care.Ports{
		Caregivers: fakeCaregivers{f}, Consents: fakeConsents{f}, DecisionMakers: fakeDecisionMakers{f},
		ExerciseFits: fakeExerciseFits{f}, Files: fakeFiles{f}, Shifts: shifts.Calendar{},
		DaysOff: care.WeeklyDaysOff{},
	}
}

type (
	fakeCaregivers     struct{ *fakes }
	fakeConsents       struct{ *fakes }
	fakeDecisionMakers struct{ *fakes }
	fakeExerciseFits   struct{ *fakes }
	fakeFiles          struct{ *fakes }
)

func (f fakeCaregivers) WhoMaySee(_ context.Context, _ *ent.Client, _ uuid.UUID, group care.Group) ([]int64, error) {
	return f.CaregiverGroups[group], nil
}

func (f fakeConsents) UsesApp(_ context.Context, _ *ent.Client, id uuid.UUID) (bool, error) {
	return slices.Contains(f.AppUsers, id), nil
}

func (f fakeConsents) UseSigningCode(_ context.Context, _ *ent.Client, id uuid.UUID, code string) (bool, error) {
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
