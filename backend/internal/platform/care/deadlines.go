package care

import (
	"context"
	"errors"
	"slices"
	"time"

	"preludehealth/backend/ent"
)

const (
	daysOffWindow    = 60
	maxDaysOffInARow = 366
)

type WeeklyDaysOff struct{}

func (WeeklyDaysOff) Between(_ context.Context, _ *ent.Client, kind DeadlineKind, from, to time.Time) ([]time.Time, error) {
	if kind != ClinicDeadline {
		return nil, nil
	}
	var daysOff []time.Time
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			daysOff = append(daysOff, day)
		}
	}
	return daysOff, nil
}

func (c *Clinic) AfterWorkingDays(
	ctx context.Context, db *ent.Client, kind DeadlineKind, from time.Time, days int,
) (time.Time, error) {
	if days <= 0 {
		return from, nil
	}
	counted := 0
	return c.findWorkingDay(ctx, db, kind, from, func() bool {
		counted++
		return counted == days
	})
}

func (c *Clinic) AfterDays(
	ctx context.Context, db *ent.Client, kind DeadlineKind, from time.Time, days int,
) (time.Time, error) {
	dayBeforeLast := from.AddDate(0, 0, days-1)
	return c.findWorkingDay(ctx, db, kind, dayBeforeLast, func() bool { return true })
}

func (c *Clinic) IsOverdue(due time.Time) bool { return c.Today().After(due) }

func (c *Clinic) findWorkingDay(
	ctx context.Context, db *ent.Client, kind DeadlineKind, from time.Time, isWanted func() bool,
) (time.Time, error) {
	daysOffInARow := 0
	for start := from.AddDate(0, 0, 1); ; start = start.AddDate(0, 0, daysOffWindow) {
		end := start.AddDate(0, 0, daysOffWindow-1)
		daysOff, err := c.DaysOff.Between(ctx, db, kind, start, end)
		if err != nil {
			return time.Time{}, err
		}
		for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
			if slices.ContainsFunc(daysOff, day.Equal) {
				daysOffInARow++
				if daysOffInARow == maxDaysOffInARow {
					return time.Time{}, errors.New("care: the calendar has no working day for a whole year")
				}
				continue
			}
			daysOffInARow = 0
			if isWanted() {
				return day, nil
			}
		}
	}
}
