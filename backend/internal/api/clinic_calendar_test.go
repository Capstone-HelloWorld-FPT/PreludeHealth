package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/features/shifts"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

// openWeek opens all day from Monday to Friday, in the morning on Saturday, and never on Sunday.
func openWeek() M {
	var hours []M
	for weekday := 1; weekday <= 6; weekday++ {
		hours = append(hours, M{"weekday": weekday, "half": "morning", "opens_at": "07:30", "closes_at": "11:30"})
		if weekday < 6 {
			hours = append(hours, M{"weekday": weekday, "half": "afternoon", "opens_at": "13:30", "closes_at": "17:00"})
		}
	}
	return M{"opening_hours": hours}
}

func dayOff(from, to, half, kind string) M {
	return M{"from": from, "to": to, "half": half, "kind": kind, "name": "Nghỉ"}
}

func TestDeadlinesFollowTheClinicsCalendar(t *testing.T) {
	a := newApp(t)
	admin := a.person(adminMay...)
	// A Friday.
	a.ahead = time.Until(care.StartOf(care.ParseDay("2030-03-01")).Add(9 * hours))

	want := func(what string, kind care.DeadlineKind, count func(*care.Clinic, care.DeadlineKind) (time.Time, error), day string) {
		t.Helper()
		got, err := count(a.clinic, kind)
		a.noError(err)
		a.check(got.Format(time.DateOnly) == day, what+": "+got.Format(time.DateOnly)+", want "+day)
	}
	working := func(from string, days int) func(*care.Clinic, care.DeadlineKind) (time.Time, error) {
		return func(c *care.Clinic, kind care.DeadlineKind) (time.Time, error) {
			return c.AfterWorkingDays(ctx, a.db, kind, care.ParseDay(from), days)
		}
	}
	running := func(from string, days int) func(*care.Clinic, care.DeadlineKind) (time.Time, error) {
		return func(c *care.Clinic, kind care.DeadlineKind) (time.Time, error) {
			return c.AfterDays(ctx, a.db, kind, care.ParseDay(from), days)
		}
	}

	// Without opening hours the clinic rests at weekends, and a legal deadline skips nothing.
	want("clinic, no hours", care.ClinicDeadline, working("2030-03-01", 1), "2030-03-04")
	want("legal, no hours", care.LegalDeadline, working("2030-03-01", 1), "2030-03-02")

	a.put(admin, "/api/opening-hours", openWeek()).want(204)
	want("half a day of work counts", care.ClinicDeadline, working("2030-03-01", 1), "2030-03-02")
	want("both skip the weekly day off", care.LegalDeadline, working("2030-03-02", 1), "2030-03-04")

	a.post(admin, "/api/clinic-closures", dayOff("2030-03-05", "2030-03-05", "whole", "legal")).want(201)
	a.post(admin, "/api/clinic-closures", dayOff("2030-03-06", "2030-03-06", "whole", "clinic")).want(201)
	a.post(admin, "/api/clinic-closures", dayOff("2030-03-07", "2030-03-07", "morning", "clinic")).want(201)
	a.post(admin, "/api/clinic-closures", dayOff("2030-03-09", "2030-03-09", "morning", "clinic")).want(201)
	want("clinic, working days", care.ClinicDeadline, working("2030-03-04", 1), "2030-03-07")
	want("legal, working days", care.LegalDeadline, working("2030-03-04", 1), "2030-03-06")
	want("clinic, last day off", care.ClinicDeadline, running("2030-03-01", 4), "2030-03-07")
	want("legal, last day off", care.LegalDeadline, running("2030-03-01", 4), "2030-03-06")
	want("days off in between count", care.ClinicDeadline, running("2030-03-01", 7), "2030-03-08")
	want("the only half that opens is off", care.ClinicDeadline, running("2030-03-01", 8), "2030-03-11")
	want("legal ignores that half", care.LegalDeadline, running("2030-03-01", 8), "2030-03-09")
}

func TestADayOffClosesShiftsAndKeepsTheirBookings(t *testing.T) {
	p := treatWithNumbers(t)
	admin, desk, manager := p.person(adminMay...), p.person(deskMay...), p.person(rbac.ClinicShiftsManage)
	p.set("slot_minutes", "30")
	p.set("slot_capacity", "1")
	p.approved(p.technique("Tập ngồi"))
	physio := p.therapist("physical")
	p.assign(physio, "physical")
	day := p.clinic.Today().AddDate(0, 0, 3)
	closed := day.Format(time.DateOnly)
	at8, at14 := care.StartOf(day).Add(8*hours), care.StartOf(day).Add(14*hours)
	morning, afternoon := p.openSlotAt(p.doctor, at8), p.openSlotAt(physio, at14)
	booked, session := p.book(morning), p.session(p.order("therapy"), afternoon)
	other := p.openSlotAt(p.doctor, at8.Add(24*hours))

	p.post(desk, "/api/clinic-closures", dayOff(closed, closed, "whole", "clinic")).want(403)
	p.post(admin, "/api/clinic-closures", dayOff(p.dayIn(-1), closed, "whole", "clinic")).want(422)
	p.post(admin, "/api/clinic-closures", dayOff(closed, closed, "morning", "clinic")).want(201).
		is("closed_shifts", 1).is("to_rebook", 1)
	p.check(p.db.Shift.GetX(ctx, afternoon.ShiftID).CancelledAt == nil, "the afternoon closed as well")
	p.post(admin, "/api/clinic-closures", dayOff(closed, closed, "whole", "clinic")).want(422)
	p.post(admin, "/api/clinic-closures", dayOff(closed, closed, "afternoon", "clinic")).want(201).
		is("closed_shifts", 1).is("to_rebook", 1)

	p.check(p.db.Visit.GetX(ctx, booked).Status == visit.StatusBooked, "the visit was cancelled")
	p.check(p.db.TherapySession.GetX(ctx, session).Status == therapysession.StatusBooked, "the session was cancelled")
	p.check(p.openCalls(calltask.KindRebook) == 2, "the reception doesn't have both to move")
	p.check(p.db.Shift.GetX(ctx, other.ShiftID).CancelledAt == nil, "another day's shift closed")

	add := M{"client_key": uuid.New(), "staff_id": p.doctor.id, "starts_at": at8, "ends_at": at8.Add(2 * hours)}
	p.post(manager, "/api/shifts", add).refused("clinic_closed")
	p.patch(desk, visitPath(booked, ""), at(other)).want(200)
	p.check(p.openCalls(calltask.KindRebook) == 1, "the moved visit is still listed")

	id := p.get(manager, "/api/clinic-calendar?from="+closed+"&to="+closed).want(200).has("closures", 2).get("closures.0.id").(string)
	p.delete(admin, "/api/clinic-closures/"+id).want(204)
	p.post(manager, "/api/shifts", add).want(201)
}

func TestAShiftStaysWithinTheOpeningHours(t *testing.T) {
	p := treatWithNumbers(t)
	admin, manager := p.person(adminMay...), p.person(rbac.ClinicShiftsManage)
	p.set("slot_minutes", "30")
	p.set("slot_capacity", "1")
	for _, bad := range []M{
		{"weekday": 1, "half": "morning", "opens_at": "07:30", "closes_at": "12:30"},
		{"weekday": 1, "half": "afternoon", "opens_at": "17:00", "closes_at": "13:00"},
	} {
		p.put(admin, "/api/opening-hours", M{"opening_hours": []M{bad}}).want(422)
	}
	p.put(manager, "/api/opening-hours", openWeek()).want(403)
	p.put(admin, "/api/opening-hours", openWeek()).want(204)

	add := func(day time.Time, from, until time.Duration) response {
		start := care.StartOf(day)
		return p.post(manager, "/api/shifts", M{
			"client_key": uuid.New(), "staff_id": p.doctor.id, "starts_at": start.Add(from), "ends_at": start.Add(until),
		})
	}
	monday := care.MondayOf(p.clinic.Today()).AddDate(0, 0, 7)
	add(monday, 7*hours, 11*hours).refused("clinic_closed")
	add(monday, 8*hours, 17*hours).refused("clinic_closed")
	add(monday, 13*hours+30*time.Minute, 17*hours).want(201)
	add(monday.AddDate(0, 0, 5), 14*hours, 16*hours).refused("clinic_closed")
	add(monday.AddDate(0, 0, 6), 8*hours, 10*hours).refused("clinic_closed")
}

func TestSomebodyIsRemindedOnceToEnterNextYear(t *testing.T) {
	a := newApp(t)
	admin := a.person(adminMay...)
	remind := func(day string) int {
		a.ahead = time.Until(care.StartOf(care.ParseDay(day)).Add(9 * hours))
		a.noError((&shifts.Feature{Clinic: a.clinic}).RemindNextYear(ctx))
		return a.hears(admin, "clinic_closures.next_year")
	}
	a.check(remind("2030-12-01") == 0, "reminded too early")
	a.check(remind("2030-12-02") == 1 && remind("2030-12-20") == 1, "not reminded once")
	a.post(admin, "/api/clinic-closures", dayOff("2032-01-01", "2032-01-01", "whole", "legal")).want(201)
	a.check(remind("2031-12-10") == 1, "reminded although next year is entered")
}
