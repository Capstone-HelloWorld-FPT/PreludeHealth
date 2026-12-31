package api_test

import (
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/internal/features/shifts"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

type planning struct {
	*app
	manager, desk person
	// day is far enough away that nothing on it is over.
	day time.Time
}

func planShifts(t *testing.T) planning {
	a := newApp(t)
	p := planning{a, a.person(rbac.ClinicShiftsManage), a.person(registrarMay...), a.clinic.Today().AddDate(0, 0, 3)}
	a.set("slot_minutes", "30")
	a.set("slot_capacity", "1")
	return p
}

func (p planning) between(from, to time.Duration) M {
	start := care.StartOf(p.day)
	return M{"starts_at": start.Add(from), "ends_at": start.Add(to)}
}

func (p planning) add(who person, from, to time.Duration) response {
	p.Helper()
	body := p.between(from, to)
	body["client_key"], body["staff_id"] = uuid.New(), who.id
	return p.post(p.manager, "/api/shifts", body)
}

func (p planning) confirm(ids ...uuid.UUID) response {
	p.Helper()
	return p.put(p.manager, "/api/shifts/confirmations", M{"shift_ids": ids}).want(200)
}

func (p planning) week() string {
	date := p.day.Format(time.DateOnly)
	return "?from=" + date + "&to=" + date
}

func (p planning) book(shift uuid.UUID, at time.Duration) response {
	p.Helper()
	patient := p.post(p.desk, "/api/patients", newPatient(M{"phone": fmt.Sprintf("09%08d", time.Now().UnixNano()%1e8)})).want(201).get("patient.id")
	return p.post(p.desk, "/api/visits", M{
		"client_key": uuid.New(), "patient_id": patient, "kind": "first", "shift_id": shift, "starts_at": care.StartOf(p.day).Add(at),
	})
}

func TestADraftIsNeverChosenOrBooked(t *testing.T) {
	p := planShifts(t)
	doctor := p.doctor()
	id := p.add(doctor, 8*hours, 10*hours).want(201).is("shift.is_confirmed", false).id("shift.id")

	calendar := shifts.Calendar{}
	isUsed := func() int {
		t.Helper()
		working, err := calendar.IsWorking(ctx, p.db, doctor.id, care.StartOf(p.day).Add(9*hours))
		p.noError(err)
		planned, err := calendar.HasShiftInWeek(ctx, p.db, doctor.id, care.MondayOf(p.day))
		p.noError(err)
		free, err := calendar.NextFree(ctx, p.db, doctor.id, p.clinic.Now(), 0)
		p.noError(err)
		count := len(free)
		for _, is := range []bool{working, planned} {
			if is {
				count++
			}
		}
		return count
	}
	p.check(isUsed() == 0, "somebody is chosen from a draft")
	p.get(p.desk, "/api/free-slots?date="+p.day.Format(time.DateOnly)).want(200).has("slots", 0)
	p.get(p.desk, "/api/shifts"+p.week()).want(200).has("shifts", 0)
	p.get(doctor, "/api/me/shifts"+p.week()).want(200).has("shifts", 0)
	p.get(p.manager, "/api/shifts"+p.week()).want(200).has("shifts", 1)
	p.book(id, 8*hours).refused("shift_not_confirmed")

	p.send("PUT", "/api/shifts/confirmations", p.desk.token, M{"shift_ids": []uuid.UUID{id}}).want(403)
	// The slots follow the settings of the moment it is confirmed.
	p.set("slot_minutes", "60")
	p.confirm(id).has("confirmed", 1)
	p.check(isUsed() == 4, "the confirmed shift isn't used")
	p.get(p.desk, "/api/shifts"+p.week()).want(200).has("shifts", 1).is("shifts.0.is_confirmed", true)
	p.get(doctor, "/api/me/shifts"+p.week()).want(200).has("shifts", 1)
	p.get(p.desk, "/api/me/shifts"+p.week()).want(403)
	p.book(id, 8*hours).want(201)
}

func TestADraftIsCheckedAgainWhenItIsConfirmed(t *testing.T) {
	p := planShifts(t)
	first, second := p.doctor(), p.doctor()
	closed := p.add(first, 8*hours, 10*hours).want(201).id("shift.id")
	kept := p.add(second, 14*hours, 16*hours).want(201).id("shift.id")
	p.db.PracticeRegistration.Update().Where(practiceregistration.AccountIDEQ(first.id)).ClearCompletedOn().ExecX(ctx)
	p.confirm(closed, kept).has("confirmed", 1).is("confirmed.0", kept).has("refused", 1).is("refused.0.shift_id", closed)
	p.check(p.logged("shift.confirmed") == 1, "confirming wasn't logged once")
}

func TestAShiftChangesWithinTheRegisteredHoursAndKeepsItsBookings(t *testing.T) {
	p := planShifts(t)
	doctor := p.doctor()
	weekday := (int(p.day.Weekday())+6)%7 + 1
	p.db.PracticeRegistration.Delete().ExecX(ctx)
	p.db.PracticeRegistration.Create().SetAccountID(doctor.id).SetVersionNo(1).SetEmployment(practiceregistration.EmploymentPermanent).
		SetLicenseNo("1").SetScope("1").SetCompletedOn(p.clinic.Today()).SetCreatedBy(doctor.id).
		SetHours([]schema.PracticeHours{
			{Place: "clinic", Weekday: weekday, StartsAt: "08:00", EndsAt: "10:00"},
			{Place: "clinic", Weekday: weekday, StartsAt: "10:00", EndsAt: "11:00"},
			{Place: "elsewhere", Weekday: weekday, StartsAt: "13:00", EndsAt: "17:00"},
		}).ExecX(ctx)
	p.add(doctor, 7*hours, 10*hours).refused("outside_registered_hours")
	p.add(doctor, 13*hours, 15*hours).refused("outside_registered_hours")
	id := p.add(doctor, 8*hours, 10*hours).want(201).id("shift.id")
	path := "/api/shifts/" + id.String()
	p.put(p.desk, path, p.between(8*hours, 11*hours)).want(403)
	p.put(p.manager, path, p.between(8*hours, 12*hours)).refused("outside_registered_hours")
	p.confirm(id).has("confirmed", 1)
	p.book(id, 9*hours).want(201)

	p.put(p.manager, path, p.between(9*hours+30*time.Minute, 11*hours)).refused("shift_booked")
	// The booking would no longer start with a slot.
	p.put(p.manager, path, p.between(8*hours+15*time.Minute, 11*hours)).refused("shift_booked")
	p.put(p.manager, path, p.between(8*hours+30*time.Minute, 11*hours)).want(200).
		is("shift.booked", 1).is("shift.is_confirmed", true)
	p.check(p.logged("shift.changed") == 1, "the change wasn't logged once")
	p.put(p.manager, "/api/shifts/"+uuid.NewString(), p.between(8*hours, 9*hours)).want(404)
}

func TestACollaboratorOffersTimeAndConfirmsTheirShifts(t *testing.T) {
	p := planShifts(t)
	guest, permanent := p.doctor(), p.doctor()
	p.db.PracticeRegistration.Delete().Where(practiceregistration.AccountIDEQ(guest.id)).ExecX(ctx)
	p.db.PracticeRegistration.Create().SetAccountID(guest.id).SetVersionNo(1).SetEmployment(practiceregistration.EmploymentCollaborator).
		SetLicenseNo("1").SetScope("1").SetHours(wholeWeek()).SetCompletedOn(p.clinic.Today()).SetCreatedBy(guest.id).ExecX(ctx)
	offer := func(who person, from, to time.Duration) response {
		body := p.between(from, to)
		body["client_key"] = uuid.New()
		return p.post(who, "/api/me/availabilities", body)
	}

	p.add(guest, 8*hours, 10*hours).refused("outside_availability")
	offer(permanent, 8*hours, 10*hours).refused("not_a_collaborator")
	offer(p.desk, 8*hours, 10*hours).want(403)
	offer(guest, 10*hours, 8*hours).want(422)
	offered := offer(guest, 8*hours, 11*hours).want(201).id("availability.id")
	offer(guest, 10*hours, 12*hours).want(422)
	p.get(p.manager, "/api/shifts"+p.week()).want(200).has("availabilities", 1).is("availabilities.0.staff_id", guest.id)
	p.get(p.desk, "/api/shifts"+p.week()).want(200).has("availabilities", 0)

	p.add(guest, 8*hours, 12*hours).refused("outside_availability")
	id := p.add(guest, 8*hours, 10*hours).want(201).id("shift.id")
	p.check(p.hears(guest, "shift.to_confirm") == 1, "the collaborator wasn't asked")
	p.confirm(id).has("confirmed", 0).has("refused", 1)
	noConflict := "/api/me/shifts/" + id.String() + "/no-conflict"
	p.put(permanent, noConflict, nil).refused("not_a_collaborator")
	p.get(guest, "/api/me/shifts"+p.week()).want(200).is("is_collaborator", true).is("shifts.0.has_no_conflict", false)
	p.put(guest, noConflict, nil).want(204)
	p.confirm(id).has("confirmed", 1)

	withdraw := "/api/me/availabilities/" + offered.String()
	p.delete(permanent, withdraw).want(404)
	p.delete(guest, withdraw).refused("availability_used")
	path := "/api/shifts/" + id.String()
	p.put(p.manager, path, p.between(8*hours, 9*hours)).want(200).is("shift.is_confirmed", true)
	// Longer than what they agreed to, so they are asked again.
	p.put(p.manager, path, p.between(8*hours, 11*hours)).want(200).is("shift.is_confirmed", false).is("shift.has_no_conflict", false)
	p.check(p.hears(guest, "shift.to_confirm") == 2, "the collaborator wasn't asked again")
	p.put(guest, noConflict, nil).want(204)
	p.confirm(id).has("confirmed", 1)
	p.book(id, 8*hours).want(201)
	p.put(p.manager, path, p.between(8*hours, 10*hours)).want(200)
	p.put(p.manager, path, p.between(8*hours, 11*hours)).refused("shift_booked")
}

func TestAChangedShiftKeepsWhoItsOwnerCovers(t *testing.T) {
	p := treatWithNumbers(t)
	manager, assigner := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsCoversAssign)
	p.set("slot_minutes", "30")
	p.set("slot_capacity", "1")
	covering := p.app.doctor()
	start := care.StartOf(p.clinic.Today().AddDate(0, 0, 3)).Add(8 * hours)
	slot := p.openSlotAt(p.doctor, start)
	covered := p.book(slot)
	theirs := p.openSlotAt(covering, start)
	p.db.Shift.UpdateOneID(theirs.ShiftID).SetEndsAt(start.Add(2 * hours)).ExecX(ctx)
	p.put(assigner, visitPath(covered, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)

	path := shiftPath(theirs.ShiftID)
	p.put(manager, path, M{"starts_at": start.Add(hours), "ends_at": start.Add(2 * hours)}).refused("shift_booked")
	p.put(manager, path, M{"starts_at": start, "ends_at": start.Add(hours)}).want(200)
}

func TestReceptionistsAtOnceNeverOverfillASlot(t *testing.T) {
	p := planShifts(t)
	p.set("slot_capacity", "2")
	id := p.add(p.doctor(), 8*hours, 10*hours).want(201).id("shift.id")
	p.confirm(id).has("confirmed", 1)

	const receptionists = 6
	var booked, full atomic.Int32
	var wg sync.WaitGroup
	for i := range receptionists {
		desk := p.person(registrarMay...)
		patient := p.post(desk, "/api/patients", newPatient(M{"phone": fmt.Sprintf("091000000%d", i)})).want(201).get("patient.id")
		wg.Go(func() {
			answer := p.post(desk, "/api/visits", M{
				"client_key": uuid.New(), "patient_id": patient, "kind": "first", "shift_id": id,
				"starts_at": care.StartOf(p.day).Add(8 * hours),
			})
			switch answer.Code {
			case http.StatusCreated:
				booked.Add(1)
			case http.StatusConflict:
				full.Add(1)
			}
		})
	}
	wg.Wait()
	p.check(booked.Load() == 2 && full.Load() == receptionists-2, fmt.Sprintf("%d booked, %d refused", booked.Load(), full.Load()))
}
