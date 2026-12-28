package api_test

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/features/shifts"
	"preludehealth/backend/internal/platform/care"
)

// fakes stands in for the parts that aren't built. As in a new clinic, nobody agreed to anything and no exercise suits
// anybody, until a test says so.
type fakes struct {
	LockedItems     []uuid.UUID
	CaregiverGroups map[care.Group][]int64
	AppUsers        []uuid.UUID
	SigningCodes    map[uuid.UUID]string
	DecisionMaker   care.DecisionMaker
	Fits            map[uuid.UUID]care.ExerciseFit
	UsableFiles     []uuid.UUID
}

func (f *fakes) ports() care.Ports {
	return care.Ports{
		Alerts: fakeAlerts{f}, Caregivers: fakeCaregivers{f}, Consents: fakeConsents{f}, DecisionMakers: fakeDecisionMakers{f},
		Deadlines: fakeDeadlines{}, ExerciseFits: fakeExerciseFits{f}, Files: fakeFiles{f}, Shifts: shifts.Calendar{},
	}
}

type (
	fakeAlerts         struct{ *fakes }
	fakeCaregivers     struct{ *fakes }
	fakeConsents       struct{ *fakes }
	fakeDecisionMakers struct{ *fakes }
	fakeDeadlines      struct{}
	fakeExerciseFits   struct{ *fakes }
	fakeFiles          struct{ *fakes }
)

func (f fakeAlerts) IsLocked(_ context.Context, _ *ent.Client, id uuid.UUID) (bool, error) {
	return slices.Contains(f.LockedItems, id), nil
}

func (f fakeCaregivers) WhoMaySee(_ context.Context, _ *ent.Client, _ uuid.UUID, group care.Group) ([]int64, error) {
	return f.CaregiverGroups[group], nil
}

func (f fakeConsents) UsesApp(_ context.Context, _ *ent.Client, id uuid.UUID) (bool, error) {
	return slices.Contains(f.AppUsers, id), nil
}

func (f fakeConsents) UseSigningCode(_ context.Context, _ *ent.Client, id uuid.UUID, code string) (bool, error) {
	return code != "" && f.SigningCodes[id] == code, nil
}

func (f fakeDecisionMakers) For(context.Context, *ent.Client, uuid.UUID) (care.DecisionMaker, error) {
	if f.DecisionMaker.Kind == "" {
		return care.DecisionMaker{Kind: care.PatientDecides}, nil
	}
	return f.DecisionMaker, nil
}

// The fake clinic never closes.
func (fakeDeadlines) AfterWorkingDays(_ context.Context, _ *ent.Client, from time.Time, days int) (time.Time, error) {
	return from.AddDate(0, 0, days), nil
}

func (f fakeExerciseFits) For(context.Context, *ent.Client, uuid.UUID) (map[uuid.UUID]care.ExerciseFit, error) {
	return f.Fits, nil
}

func (f fakeFiles) IsUsable(_ context.Context, _ *ent.Client, id uuid.UUID, _ string, _ int64) (bool, error) {
	return slices.Contains(f.UsableFiles, id), nil
}
