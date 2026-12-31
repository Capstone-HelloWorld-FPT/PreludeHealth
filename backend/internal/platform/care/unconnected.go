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
		ExerciseFits: noExerciseFits{}, Files: noFiles{}, Shifts: noShifts{}, DaysOff: noDaysOff{}, Suggester: noSuggester{},
	}
}

type (
	noCaregivers     struct{}
	noConsents       struct{}
	noDaysOff        struct{}
	noDecisionMakers struct{}
	noExerciseFits   struct{}
	noFiles          struct{}
	noShifts         struct{}
	noSuggester      struct{}
)

func (noCaregivers) WhoMaySee(context.Context, *ent.Client, uuid.UUID, Group) ([]int64, error) {
	return nil, rest.NotConnected("người nhà")
}

func (noCaregivers) LinksOf(context.Context, *ent.Client, int64) ([]CaregiverLink, error) {
	return nil, rest.NotConnected("người nhà")
}

func (noCaregivers) LinkedTo(context.Context, *ent.Client, uuid.UUID) ([]int64, error) {
	return nil, rest.NotConnected("người nhà")
}

func (noConsents) UsesApp(context.Context, *ent.Client, uuid.UUID) (bool, error) {
	return false, rest.NotConnected("đồng ý của người bệnh")
}

func (noConsents) SendSigningCode(context.Context, *ent.Client, uuid.UUID, Signing) error {
	return rest.NotConnected("mã ký xác nhận")
}

func (noConsents) UseSigningCode(context.Context, *ent.Client, uuid.UUID, Signing, string) (bool, error) {
	return false, rest.NotConnected("mã ký xác nhận")
}

func (noConsents) Agrees(context.Context, *ent.Client, uuid.UUID, Purpose) (bool, error) {
	return false, rest.NotConnected("đồng ý từng mục đích")
}

func (noDecisionMakers) For(context.Context, *ent.Client, uuid.UUID) (DecisionMaker, error) {
	return DecisionMaker{}, rest.NotConnected("người đại diện quyết định")
}

func (noExerciseFits) For(context.Context, *ent.Client, uuid.UUID) (map[uuid.UUID]ExerciseFit, error) {
	return nil, rest.NotConnected("quy tắc bài tập")
}

func (noFiles) IsUsable(context.Context, *ent.Client, uuid.UUID, string, int64) (bool, error) {
	return false, rest.NotConnected("tệp đính kèm")
}

func (noShifts) Hold(context.Context, *ent.Client, uuid.UUID, time.Time) (Slot, error) {
	return Slot{}, rest.NotConnected("ca làm việc")
}

func (noShifts) HoldCover(context.Context, *ent.Client, int64, time.Time) (bool, error) {
	return false, rest.NotConnected("ca làm việc")
}

func (noShifts) IsWorking(context.Context, *ent.Client, int64, time.Time) (bool, error) {
	return false, rest.NotConnected("ca làm việc")
}

func (noShifts) HasShiftInWeek(context.Context, *ent.Client, int64, time.Time) (bool, error) {
	return false, rest.NotConnected("ca làm việc")
}

func (noShifts) NextFree(context.Context, *ent.Client, int64, time.Time, int) ([]Slot, error) {
	return nil, rest.NotConnected("ca làm việc")
}

func (noDaysOff) Between(context.Context, *ent.Client, DeadlineKind, time.Time, time.Time) ([]time.Time, error) {
	return nil, rest.NotConnected("lịch nghỉ")
}

func (noSuggester) Model() string { return "" }

func (noSuggester) Suggest(context.Context, SuggestionRequest) ([]SuggestedExercise, error) {
	return nil, rest.NotConnected("AI gợi ý bài tập")
}
