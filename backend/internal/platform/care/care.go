// Package care is what the treatment, staffing and booking slices share: who an account is to a patient and what that
// lets it do, the episode being treated, whom to tell, and the parts of the system that aren't built yet.
package care

import (
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/rbac"
)

// Clinic is one running clinic. Functions that take a client join the caller's transaction with it.
type Clinic struct {
	DB      *ent.Client
	Checker *rbac.Checker
	// Clock is time.Now, except in tests.
	Clock func() time.Time
	Ports
}

// Now is cut to what PostgreSQL keeps, so a time that was just stored equals the one read back.
func (c *Clinic) Now() time.Time { return c.Clock().UTC().Truncate(time.Microsecond) }

// Vietnam has had no daylight saving since 1975, so a fixed offset is exact.
var vietnam = time.FixedZone("ICT", 7*60*60)

// DateOf is the clinic's day at this moment. Days are midnight in UTC, as date columns are read.
func DateOf(at time.Time) time.Time {
	year, month, day := at.In(vietnam).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func InClinicTime(at time.Time) time.Time { return at.In(vietnam) }

func (c *Clinic) Today() time.Time { return DateOf(c.Now()) }

// StartOf is the first moment of the clinic's day.
func StartOf(day time.Time) time.Time { return day.Add(-7 * time.Hour) }

// MondayOf is the first day of the week.
func MondayOf(day time.Time) time.Time { return day.AddDate(0, 0, -(int(day.Weekday())+6)%7) }

// AddMonths stays in the month it reaches: three months after 30 November is the last day of February.
func AddMonths(day time.Time, months int) time.Time {
	later := day.AddDate(0, months, 0)
	if later.Day() != day.Day() {
		later = later.AddDate(0, 0, -later.Day())
	}
	return later
}

// ParseDay reads a day that Huma has already checked with format:"date".
func ParseDay(day string) time.Time {
	parsed, _ := time.Parse(time.DateOnly, day)
	return parsed
}

// Day writes a day for the API.
func Day(day *time.Time) *string {
	if day == nil {
		return nil
	}
	text := day.Format(time.DateOnly)
	return &text
}
