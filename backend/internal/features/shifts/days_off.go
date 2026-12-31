package shifts

import (
	"context"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicclosure"
	"preludehealth/backend/ent/openinghours"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

const noon = "12:00"

// DaysOff is care.DaysOff on the clinic's opening hours and closures.
type DaysOff struct{}

var _ care.DaysOff = DaysOff{}

// IsEntered says whether the clinic has said when it opens.
func (DaysOff) IsEntered(ctx context.Context, db *ent.Client) (bool, error) {
	return db.OpeningHours.Query().Exist(ctx)
}

// Between returns the days without any half that is open. Until the clinic has entered its opening hours, its own
// deadlines skip Saturdays and Sundays and the legal ones skip no weekday, so those never come too late.
func (DaysOff) Between(
	ctx context.Context, db *ent.Client, kind care.DeadlineKind, from, to time.Time,
) ([]time.Time, error) {
	hours, err := db.OpeningHours.Query().All(ctx)
	if err != nil {
		return nil, err
	}
	query := db.ClinicClosure.Query().Where(clinicclosure.DayGTE(from), clinicclosure.DayLTE(to))
	if kind == care.LegalDeadline {
		query.Where(clinicclosure.KindEQ(clinicclosure.KindLegal))
	}
	closures, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	var daysOff []time.Time
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		isWeekend := day.Weekday() == time.Saturday || day.Weekday() == time.Sunday
		if len(hours) == 0 && kind == care.ClinicDeadline && isWeekend || len(openOn(day, hours, closures)) == 0 {
			daysOff = append(daysOff, day)
		}
	}
	return daysOff, nil
}

// openOn is when the clinic is open that day, the morning first. Without opening hours every half is open.
func openOn(day time.Time, hours []*ent.OpeningHours, closures []*ent.ClinicClosure) []*ent.OpeningHours {
	weekday := int(day.Weekday())
	if len(hours) == 0 {
		hours = []*ent.OpeningHours{
			{Weekday: weekday, Half: openinghours.HalfMorning, OpensAt: "00:00", ClosesAt: noon},
			{Weekday: weekday, Half: openinghours.HalfAfternoon, OpensAt: noon, ClosesAt: "24:00"},
		}
	}
	var open []*ent.OpeningHours
	for _, h := range hours {
		isClosed := slices.ContainsFunc(closures, func(c *ent.ClinicClosure) bool {
			return c.Day.Equal(day) && (c.Half == clinicclosure.HalfWhole || string(c.Half) == string(h.Half))
		})
		if h.Weekday == weekday && !isClosed {
			open = append(open, h)
		}
	}
	slices.SortFunc(open, func(a, b *ent.OpeningHours) int {
		if a.OpensAt < b.OpensAt {
			return -1
		}
		return 1
	})
	return open
}

// requireOpen refuses a shift that isn't within the opening hours of one morning or afternoon. The calendar can't change until the transaction ends.
func requireOpen(ctx context.Context, db *ent.Client, from, to time.Time) error {
	if _, err := db.ExecContext(ctx, "SELECT pg_advisory_xact_lock_shared(hashtext('clinic_calendar'))"); err != nil {
		return err
	}
	hours, err := db.OpeningHours.Query().All(ctx)
	if err != nil {
		return err
	}
	day := care.DateOf(from)
	closures, err := db.ClinicClosure.Query().Where(clinicclosure.DayEQ(day)).All(ctx)
	if err != nil {
		return err
	}
	open := openOn(day, hours, closures)
	if len(open) == 0 {
		return rest.Refuse("clinic_closed", "Phòng khám nghỉ ngày này.")
	}
	startsAt, endsAt := care.InClinicTime(from).Format("15:04"), care.InClinicTime(to).Format("15:04")
	isInOneHalf := slices.ContainsFunc(open, func(h *ent.OpeningHours) bool { return startsAt >= h.OpensAt && endsAt <= h.ClosesAt })
	if !isInOneHalf {
		return rest.Refuse("clinic_closed", "Ca làm việc phải nằm trong giờ mở cửa của buổi sáng hoặc buổi chiều.")
	}
	return nil
}

// lockCalendar waits for the shifts being added, and holds off new ones until the transaction ends.
func lockCalendar(ctx context.Context, db *ent.Client) error {
	_, err := db.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext('clinic_calendar'))")
	return err
}
