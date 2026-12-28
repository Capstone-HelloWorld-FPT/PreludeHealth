package care

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/rest"
)

// Unconnected answers for every part that isn't built with a 503, so nobody treats a patient on a made-up answer.
func Unconnected() Ports {
	return Ports{
		Caregivers: noCaregivers{}, Consents: noConsents{}, DecisionMakers: noDecisionMakers{},
		ExerciseFits: noExerciseFits{}, Files: noFiles{}, Shifts: noShifts{},
	}
}

type (
	noCaregivers     struct{}
	noConsents       struct{}
	noDecisionMakers struct{}
	noExerciseFits   struct{}
	noFiles          struct{}
	noShifts         struct{}
)

func (noCaregivers) WhoMaySee(context.Context, *ent.Client, uuid.UUID, Group) ([]int64, error) {
	return nil, rest.NotConnected("caregivers")
}

func (noConsents) UsesApp(context.Context, *ent.Client, uuid.UUID) (bool, error) {
	return false, rest.NotConnected("patients' consents")
}

func (noConsents) UseSigningCode(context.Context, *ent.Client, uuid.UUID, string) (bool, error) {
	return false, rest.NotConnected("signing codes")
}

func (noDecisionMakers) For(context.Context, *ent.Client, uuid.UUID) (DecisionMaker, error) {
	return DecisionMaker{}, rest.NotConnected("who decides for a patient")
}

func (noExerciseFits) For(context.Context, *ent.Client, uuid.UUID) (map[uuid.UUID]ExerciseFit, error) {
	return nil, rest.NotConnected("the exercise rules")
}

func (noFiles) IsUsable(context.Context, *ent.Client, uuid.UUID, string, int64) (bool, error) {
	return false, rest.NotConnected("attached files")
}

func (noShifts) Hold(context.Context, *ent.Client, uuid.UUID, time.Time) (Slot, error) {
	return Slot{}, rest.NotConnected("shifts")
}

func (noShifts) IsWorking(context.Context, *ent.Client, int64, time.Time) (bool, error) {
	return false, rest.NotConnected("shifts")
}

func (noShifts) HasShiftInWeek(context.Context, *ent.Client, int64, time.Time) (bool, error) {
	return false, rest.NotConnected("shifts")
}

func (noShifts) NextFree(context.Context, *ent.Client, int64, time.Time, int) ([]Slot, error) {
	return nil, rest.NotConnected("shifts")
}
