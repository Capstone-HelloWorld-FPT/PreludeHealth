package datarequests

import (
	"context"
	"slices"
	"testing"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/platform/care"
)

type calendar struct {
	statutory, clinicOnly []time.Time
}

func (c calendar) Between(
	_ context.Context, _ *ent.Client, kind care.DeadlineKind, from, to time.Time,
) ([]time.Time, error) {
	days := slices.Clone(c.statutory)
	if kind == care.ClinicDeadline {
		days = append(days, c.clinicOnly...)
	}
	return slices.DeleteFunc(days, func(day time.Time) bool { return day.Before(from) || day.After(to) }), nil
}

func clinicWith(daysOff calendar) *care.Clinic {
	return &care.Clinic{Ports: care.Ports{DaysOff: daysOff}}
}

func march(day int) time.Time { return time.Date(2027, time.March, day, 0, 0, 0, 0, time.UTC) }

func TestEveryKindHasItsDays(t *testing.T) {
	ctx, clinic := context.Background(), clinicWith(calendar{})
	for _, want := range []struct {
		kind                                   datarequest.Kind
		answer, withOutsideParty, lastExtended int
	}{
		{datarequest.KindAccess, 11, 16, 21},
		{datarequest.KindCorrect, 11, 16, 21},
		{datarequest.KindProvide, 11, 16, 21},
		{datarequest.KindRestrict, 16, 21, 31},
		{datarequest.KindObject, 16, 21, 31},
		{datarequest.KindErase, 21, 31, 41},
	} {
		answer, err := answerDueOn(ctx, clinic, nil, want.kind, march(1), false)
		if err != nil || !answer.Equal(march(want.answer)) {
			t.Errorf("%s is due %s, want March %d: %v", want.kind, answer, want.answer, err)
		}
		outside, err := answerDueOn(ctx, clinic, nil, want.kind, march(1), true)
		if err != nil || !outside.Equal(march(want.withOutsideParty)) {
			t.Errorf("%s with another party is due %s, want March %d: %v", want.kind, outside, want.withOutsideParty, err)
		}
		extended, err := latestExtensionOn(ctx, clinic, nil, want.kind, answer)
		if err != nil || !extended.Equal(march(want.lastExtended)) {
			t.Errorf("%s may be extended to %s, want March %d: %v", want.kind, extended, want.lastExtended, err)
		}
	}
}

func TestOnlyDaysOffByLawMoveADeadline(t *testing.T) {
	ctx := context.Background()
	clinic := clinicWith(calendar{statutory: []time.Time{march(11), march(12)}, clinicOnly: []time.Time{march(13), march(2)}})

	answer, err := answerDueOn(ctx, clinic, nil, datarequest.KindAccess, march(1), false)
	if err != nil || !answer.Equal(march(13)) {
		t.Errorf("due %s, want March 13: %v", answer, err)
	}
	ack, err := ackDueOn(ctx, clinic, nil, march(1))
	if err != nil || !ack.Equal(march(3)) {
		t.Errorf("to be acknowledged by %s, want March 3: %v", ack, err)
	}
}
