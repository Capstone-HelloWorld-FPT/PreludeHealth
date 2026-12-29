package care_test

import (
	"context"
	"testing"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/demo"
	"preludehealth/backend/internal/platform/care"
)

func clinicWith(calendar care.DaysOff) *care.Clinic {
	return &care.Clinic{Ports: care.Ports{DaysOff: calendar}, Clock: time.Now}
}

func day(text string) time.Time { return care.ParseDay(text) }

func wantDay(t *testing.T, name string, got time.Time, err error, want string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if got.Format(time.DateOnly) != want {
		t.Errorf("%s is %s, want %s", name, got.Format(time.DateOnly), want)
	}
}

func TestTheFirstWorkingDayCountedIsTheNextOne(t *testing.T) {
	clinic := clinicWith(demo.DaysOff{})
	ctx := context.Background()
	for _, c := range []struct {
		name string
		kind care.DeadlineKind
		from string
		days int
		want string
	}{
		{"one legal day after Friday", care.LegalDeadline, "2026-03-06", 1, "2026-03-07"},
		{"one clinic day after Friday", care.ClinicDeadline, "2026-03-06", 1, "2026-03-09"},
		{"one legal day after Saturday", care.LegalDeadline, "2026-03-07", 1, "2026-03-09"},
		{"one legal day after Sunday", care.LegalDeadline, "2026-03-08", 1, "2026-03-09"},
		{"three legal days after Friday", care.LegalDeadline, "2026-03-06", 3, "2026-03-10"},
	} {
		got, err := clinic.AfterWorkingDays(ctx, nil, c.kind, day(c.from), c.days)
		wantDay(t, c.name, got, err, c.want)
	}

	lastMinute := care.DateOf(time.Date(2026, 3, 6, 16, 59, 0, 0, time.UTC))
	firstMinute := care.DateOf(time.Date(2026, 3, 6, 17, 0, 0, 0, time.UTC))
	got, err := clinic.AfterWorkingDays(ctx, nil, care.ClinicDeadline, lastMinute, 1)
	wantDay(t, "received before midnight", got, err, "2026-03-09")
	got, err = clinic.AfterWorkingDays(ctx, nil, care.LegalDeadline, firstMinute, 1)
	wantDay(t, "received after midnight", got, err, "2026-03-09")
}

func TestALegalDeadlineSkipsHolidaysButNotTheClinicsOwnDays(t *testing.T) {
	clinic := clinicWith(demo.DaysOff{})
	ctx := context.Background()

	got, err := clinic.AfterWorkingDays(ctx, nil, care.LegalDeadline, day("2026-02-26"), 1)
	wantDay(t, "legal over the clinic's day", got, err, "2026-02-27")
	got, err = clinic.AfterWorkingDays(ctx, nil, care.ClinicDeadline, day("2026-02-26"), 1)
	wantDay(t, "clinic over its own day", got, err, "2026-03-02")

	got, err = clinic.AfterWorkingDays(ctx, nil, care.LegalDeadline, day("2026-04-29"), 1)
	wantDay(t, "legal over the holidays", got, err, "2026-05-02")
	got, err = clinic.AfterWorkingDays(ctx, nil, care.ClinicDeadline, day("2026-04-29"), 1)
	wantDay(t, "clinic over the holidays", got, err, "2026-05-04")
}

func TestACountOfDaysMovesPastDaysOff(t *testing.T) {
	clinic := clinicWith(demo.DaysOff{})
	ctx := context.Background()

	got, err := clinic.AfterDays(ctx, nil, care.LegalDeadline, day("2026-03-02"), 7)
	wantDay(t, "a last day that is worked", got, err, "2026-03-09")
	got, err = clinic.AfterDays(ctx, nil, care.LegalDeadline, day("2026-04-20"), 10)
	wantDay(t, "a holiday and then another", got, err, "2026-05-02")
	got, err = clinic.AfterDays(ctx, nil, care.ClinicDeadline, day("2026-04-20"), 10)
	wantDay(t, "holidays and then a weekend", got, err, "2026-05-04")
}

type alwaysClosed struct{}

func (alwaysClosed) Between(
	_ context.Context, _ *ent.Client, _ care.DeadlineKind, from, to time.Time,
) ([]time.Time, error) {
	var daysOff []time.Time
	for closed := from; !closed.After(to); closed = closed.AddDate(0, 0, 1) {
		daysOff = append(daysOff, closed)
	}
	return daysOff, nil
}

func TestACalendarWithNoWorkingDayFails(t *testing.T) {
	clinic := clinicWith(alwaysClosed{})
	ctx := context.Background()
	if _, err := clinic.AfterWorkingDays(ctx, nil, care.LegalDeadline, day("2026-03-02"), 1); err == nil {
		t.Error("counting working days found one")
	}
	if _, err := clinic.AfterDays(ctx, nil, care.LegalDeadline, day("2026-03-02"), 1); err == nil {
		t.Error("counting days found one")
	}
}

func TestACountLongerThanAYearStillAnswers(t *testing.T) {
	clinic := clinicWith(care.WeeklyDaysOff{})
	got, err := clinic.AfterWorkingDays(context.Background(), nil, care.ClinicDeadline, day("2026-03-02"), 500)
	wantDay(t, "500 working days", got, err, "2028-01-31")
}

func TestWithoutACalendarALegalDeadlineNeverComesLate(t *testing.T) {
	withoutCalendar, withHolidays := clinicWith(care.WeeklyDaysOff{}), clinicWith(demo.DaysOff{})
	ctx := context.Background()
	for from := day("2026-01-01"); from.Before(day("2027-01-01")); from = from.AddDate(0, 0, 1) {
		early, err := withoutCalendar.AfterWorkingDays(ctx, nil, care.LegalDeadline, from, 7)
		if err != nil {
			t.Fatal(err)
		}
		late, err := withHolidays.AfterWorkingDays(ctx, nil, care.LegalDeadline, from, 7)
		if err != nil {
			t.Fatal(err)
		}
		if early.After(late) {
			t.Fatalf("from %s: %s is after %s", from.Format(time.DateOnly), early, late)
		}
	}
}
