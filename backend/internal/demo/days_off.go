package demo

import (
	"context"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
)

var sampleHolidays = []string{"01-01", "04-30", "05-01", "09-02"}

const sampleClinicDay = "02-27"

type DaysOff struct{}

func (DaysOff) IsSample() bool { return true }

func (DaysOff) Between(
	_ context.Context, _ *ent.Client, kind care.DeadlineKind, from, to time.Time,
) ([]time.Time, error) {
	var daysOff []time.Time
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		if isDayOff(kind, day) {
			daysOff = append(daysOff, day)
		}
	}
	return daysOff, nil
}

func isDayOff(kind care.DeadlineKind, day time.Time) bool {
	date := day.Format("01-02")
	isHoliday := slices.Contains(sampleHolidays, date)
	isSunday := day.Weekday() == time.Sunday
	if kind == care.LegalDeadline {
		return isSunday || isHoliday
	}
	return isSunday || isHoliday || day.Weekday() == time.Saturday || date == sampleClinicDay
}
