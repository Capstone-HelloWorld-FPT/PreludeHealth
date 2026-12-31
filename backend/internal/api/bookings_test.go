package api_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/internal/features/bookings"
	"preludehealth/backend/internal/platform/care"
)

func at(slot care.Slot) M { return M{"shift_id": slot.ShiftID, "starts_at": slot.StartsAt} }

func (t *treated) newVisit(when M) M {
	body := M{"client_key": uuid.New(), "patient_id": t.patient.ID, "episode_id": t.episode, "kind": "follow_up"}
	for key, value := range when {
		body[key] = value
	}
	return body
}

func (t *treated) book(slot care.Slot) uuid.UUID {
	t.Helper()
	return t.post(t.doctor, "/api/visits", t.newVisit(at(slot))).want(201).id("visit.id")
}

func visitPath(id uuid.UUID, rest string) string { return "/api/visits/" + id.String() + rest }

// dayIn is the clinic's day this many days from now.
func (a *app) dayIn(days int) string {
	return a.clinic.Today().AddDate(0, 0, days).Format(time.DateOnly)
}

// treatWithNumbers is a clinic that has set the numbers bookings need.
func treatWithNumbers(t *testing.T) *treated {
	t.Helper()
	p := newApp(t).treat()
	p.set("follow_up_tolerance_days", "3")
	p.set("late_change_hours", "24")
	return p
}

func (a *app) openCalls(kind calltask.Kind) int {
	return a.db.CallTask.Query().Where(calltask.KindEQ(kind), calltask.DoneAtIsNil()).CountX(ctx)
}

func (t *treated) waitForVisit(fromDay, untilDay int) string {
	t.Helper()
	return t.post(t.account, "/api/slot-waitlist", M{
		"client_key": uuid.New(), "patient_id": t.patient.ID, "kind": "visit", "wanted_from": t.dayIn(fromDay), "wanted_until": t.dayIn(untilDay),
	}).want(201).get("entry.id").(string)
}

// wantCalled wants the reception to phone only this patient about a free slot, and closes the call.
func (a *app) wantCalled(who *treated) {
	a.Helper()
	call := a.db.CallTask.Query().Where(calltask.KindEQ(calltask.KindSlotFree), calltask.DoneAtIsNil()).OnlyX(ctx)
	a.check(call.PatientID == who.patient.ID, "the wrong patient is phoned")
	call.Update().SetDoneAt(a.clinic.Now()).ExecX(ctx)
}

func TestAVisitTakesASlotOfTheMainDoctor(t *testing.T) {
	p := newApp(t).treat()
	slot, foreign := p.openSlot(p.doctor, 72*hours), p.openSlot(p.app.doctor(), 72*hours)
	p.post(p.doctor, "/api/visits", p.newVisit(at(slot))).refused("setting_missing")
	p.set("follow_up_tolerance_days", "3")
	p.post(p.person(), "/api/visits", p.newVisit(at(slot))).want(403)
	p.post(p.doctor, "/api/visits", p.newVisit(at(foreign))).want(422)
	p.post(p.doctor, "/api/visits", p.newVisit(M{"shift_id": slot.ShiftID, "starts_at": slot.EndsAt})).refused("slot_full")
	body := p.newVisit(at(slot))
	first := p.post(p.doctor, "/api/visits", body).want(201).is("visit.status", "booked")
	p.check(p.post(p.doctor, "/api/visits", body).want(201).Body.String() == first.Body.String(), "sending it again booked twice")
	p.check(p.hears(p.account, "visit.changed") == 1, "the patient wasn't told once")

	day := care.DateOf(slot.StartsAt).Format(time.DateOnly)
	p.get(p.doctor, "/api/visits?from="+day+"&to="+day).want(200).has("visits", 1)
	p.get(p.app.doctor(), "/api/visits?from="+day+"&to="+day).want(200).has("visits", 0)
}

func TestAFirstVisitGoesToWhoeverOwnsTheSlot(t *testing.T) {
	a := newApp(t)
	desk, doctor := a.person(deskMay...), a.doctor()
	patient := a.db.Patient.Create().SetFirstName("Bình").SetLastName("Lê").SetCreatedBy(desk.id).SaveX(ctx)
	slot := a.openSlot(doctor, 72*hours)
	body := M{"client_key": uuid.New(), "patient_id": patient.ID, "kind": "first", "shift_id": slot.ShiftID, "starts_at": slot.StartsAt}
	id := a.post(desk, "/api/visits", body).want(201).is("visit.doctor.id", doctor.id).id("visit.id")
	a.get(doctor, visitPath(id, "")).want(200)
	a.get(a.doctor(), visitPath(id, "")).want(403)
	// The patient has no account, so the reception phones them.
	a.check(a.openCalls(calltask.KindTellChange) == 1, "nobody phones the patient")
}

func TestAPlannedWeekWaitsForAShift(t *testing.T) {
	p := treatWithNumbers(t)
	head, desk := p.person(headMay...), p.person(deskMay...)
	id := p.post(p.doctor, "/api/visits", p.newVisit(M{"planned_week": p.dayIn(40)})).want(201).is("visit.status", "planned").id("visit.id")
	p.set("follow_up_plan_alert_days", "14")
	check := func() { p.noError((&bookings.Feature{Clinic: p.clinic}).CheckPlanned(ctx)) }
	check()
	p.check(p.hears(head, "visit.no_shift") == 0, "alerted too early")
	p.ahead = 30 * 24 * hours
	check()
	check()
	p.check(p.hears(head, "visit.no_shift") == 1 && p.hears(p.doctor, "visit.no_shift") == 1, "not alerted once")

	slot := p.openSlot(p.doctor, 10*24*hours)
	check()
	check()
	p.check(p.openCalls(calltask.KindBookPlanned) == 1, "nobody phones to pick a time")
	p.patch(desk, visitPath(id, ""), at(slot)).want(200).is("visit.status", "booked")
	p.check(p.openCalls(calltask.KindBookPlanned) == 0, "the call is still open")
}

func TestAWeekThatAlreadyHasAShiftGoesToTheReceptionAtOnce(t *testing.T) {
	p := treatWithNumbers(t)
	p.openSlot(p.doctor, 9*24*hours)
	p.post(p.doctor, "/api/visits", p.newVisit(M{"planned_week": p.dayIn(9)})).want(201)
	p.check(p.openCalls(calltask.KindBookPlanned) == 1, "nobody phones to pick a time")
}

func TestACoveringDoctorSeesThePatientOnce(t *testing.T) {
	p := treatWithNumbers(t)
	head, desk, covering := p.person(headMay...), p.person(deskMay...), p.app.doctor()
	slot := p.openSlot(p.doctor, 72*hours)
	id := p.book(slot)
	cover, choice, checkIn := visitPath(id, "/covering-doctor"), visitPath(id, "/patient-choice"), visitPath(id, "/check-in")

	p.put(desk, cover, M{"doctor_id": covering.id}).refused("shift_not_confirmed")
	p.put(desk, choice, M{"choice": "keep_day"}).refused("wrong_state")
	p.openSlotAt(covering, slot.StartsAt)
	p.put(p.doctor, cover, M{"doctor_id": covering.id}).want(403)
	p.put(head, cover, M{"doctor_id": covering.id}).want(200).is("visit.doctor.id", p.doctor.id).is("visit.patient_choice", "waiting")
	p.check(p.hears(p.account, "visit.choose_day") == 1 && p.openCalls(calltask.KindChooseDay) == 0, "the patient wasn't asked in the application")

	// The record opens to the covering doctor only while the patient is there.
	p.get(covering, p.path("/roadmap")).want(403)
	p.put(desk, checkIn, nil).refused("wrong_state")
	p.ahead = time.Until(slot.StartsAt)
	p.put(desk, checkIn, nil).want(200).is("visit.status", "checked_in").is("visit.patient_choice", "keep_day")
	p.get(covering, p.path("/roadmap")).want(200)
}

func TestTheReceptionPhonesAPatientWithoutTheApplication(t *testing.T) {
	p := treatWithNumbers(t)
	p.fakes.AppUsers = nil
	desk, covering := p.person(deskMay...), p.app.doctor()
	slot := p.openSlot(p.doctor, 72*hours)
	id := p.book(slot)
	p.openSlotAt(covering, slot.StartsAt)
	p.put(desk, visitPath(id, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)

	p.get(p.doctor, "/api/call-tasks").want(403)
	listed := p.get(desk, "/api/call-tasks").want(200).has("call_tasks", 2).
		is("call_tasks.0.kind", "tell_change").is("call_tasks.1.kind", "choose_day").is("call_tasks.1.visit_id", id)
	call := listed.get("call_tasks.1.id").(string)
	p.put(desk, "/api/call-tasks/"+call+"/result", M{"result": "Người bệnh giữ ngày"}).want(200).is("call_task.result", "Người bệnh giữ ngày")
	p.get(desk, "/api/call-tasks").want(200).has("call_tasks", 1)
	p.put(desk, visitPath(id, "/patient-choice"), M{"choice": "keep_day"}).want(200).is("visit.patient_choice", "keep_day")
	p.check(p.hears(covering, "visit.covering") == 2, "the covering doctor wasn't told")
}

func TestPatientsMoveAVisitInTimeAndNearTheChosenDay(t *testing.T) {
	p := treatWithNumbers(t)
	desk, caregiver := p.person(deskMay...), p.person()
	p.fakes.CaregiverGroups = map[care.Group][]int64{care.ScheduleGroup: {caregiver.id}}
	old, near, far := p.openSlot(p.doctor, 72*hours), p.openSlot(p.doctor, 96*hours), p.openSlot(p.doctor, 9*24*hours)
	id := p.book(old)

	p.patch(caregiver, visitPath(id, ""), at(near)).want(403)
	p.patch(p.account, visitPath(id, ""), at(far)).refused("outside_tolerance")
	// Nothing fits: the old booking stays and the patient waits for another slot.
	entry := p.waitForVisit(3, 9)
	p.get(p.account, "/api/slot-waitlist").want(403)
	p.get(desk, "/api/slot-waitlist").want(200).is("entries.0.id", entry)
	p.delete(p.account, "/api/slot-waitlist/"+entry).want(204)
	p.delete(p.account, "/api/slot-waitlist/"+entry).want(204)
	p.get(desk, "/api/slot-waitlist").want(200).has("entries", 0)

	first := p.patch(p.account, visitPath(id, ""), at(near)).want(200).is("visit.id", id)
	p.check(p.patch(p.account, visitPath(id, ""), at(near)).want(200).Body.String() == first.Body.String(), "moving it again changed it")
	kept := p.db.Visit.GetX(ctx, *p.db.Visit.GetX(ctx, id).ReplacesVisitID)
	p.check(*kept.CancelReason == "rescheduled" && *kept.ShiftID == old.ShiftID, "the old time wasn't kept")
	// Moving it twice keeps both old times.
	p.patch(desk, visitPath(id, ""), at(old)).want(200)
	second := p.db.Visit.GetX(ctx, *p.db.Visit.GetX(ctx, id).ReplacesVisitID)
	p.check(*second.ReplacesVisitID == kept.ID, "the first old time was lost")

	p.get(p.account, "/api/me/appointments").want(200).has("appointments", 1).is("appointments.0.may_change", true)
	p.get(caregiver, "/api/me/appointments?patient_id="+p.patient.ID.String()).want(200).
		has("appointments", 1).is("appointments.0.may_change", false)
	p.ahead = 50 * hours
	p.put(p.account, visitPath(id, "/cancellation"), M{"reason": "busy"}).refused("too_late")
	p.put(desk, visitPath(id, "/cancellation"), M{"reason": "busy"}).want(200)
}

func TestAFreedSlotGoesToWhoeverWaitsForThisDoctor(t *testing.T) {
	p := treatWithNumbers(t)
	waiting, stranger, desk := p.treatBy(p.doctor), p.treat(), p.person(deskMay...)
	slot, later := p.openSlot(p.doctor, 72*hours), p.openSlot(p.doctor, 74*hours)
	id := p.book(slot)
	for _, who := range []*treated{stranger, waiting, p} {
		who.waitForVisit(1, 5)
	}
	p.patch(desk, visitPath(id, ""), at(later)).want(200)
	p.wantCalled(waiting)

	p.put(p.account, visitPath(id, "/cancellation"), M{"reason": "clinic_problem"}).want(422)
	p.put(p.account, visitPath(id, "/cancellation"), M{"reason": "health", "note": "Sốt"}).want(200).is("visit.status", "cancelled")
	p.wantCalled(waiting)
	p.patch(p.account, visitPath(id, ""), at(slot)).refused("wrong_state")
}

func TestTheDoctorHearsAfterSeveralCancelledSessionsInARow(t *testing.T) {
	p := treatWithNumbers(t)
	p.set("missed_sessions_limit", "3")
	desk, physio := p.person(deskMay...), p.therapist("physical")
	p.assign(physio, "physical")
	order := p.order("assessment")
	var sessions []uuid.UUID
	for day := 2; day < 6; day++ {
		sessions = append(sessions, p.session(order, p.openSlot(physio, time.Duration(day)*24*hours)))
	}
	cancel := func(i int, who person, reason string) int {
		p.put(who, "/api/therapy-sessions/"+sessions[i].String()+"/cancellation", M{"reason": reason}).want(200).is("session.status", "cancelled")
		return p.hears(p.doctor, "session.cancelled_repeatedly")
	}
	// The clinic's own fault doesn't count, and doesn't break the run either.
	p.check(cancel(0, p.account, "busy")+cancel(1, desk, "clinic_problem")+cancel(2, p.account, "busy") == 0, "told too early")
	p.check(cancel(3, p.account, "transport") == 1 && p.openCalls(calltask.KindAskWhyCancelled) == 1, "the doctor wasn't told")
	p.check(p.hears(p.doctor, "session.missed_repeatedly") == 0, "a cancellation counted as missed")
}

func TestCancelledAndMissedSessionsDoNotMakeOneRun(t *testing.T) {
	p := treatWithNumbers(t)
	p.set("missed_sessions_limit", "3")
	desk, physio := p.person(deskMay...), p.therapist("physical")
	p.assign(physio, "physical")
	order := p.order("assessment")
	for day := 2; day <= 3; day++ {
		id := p.session(order, p.openSlot(physio, time.Duration(day)*24*hours))
		p.put(p.account, "/api/therapy-sessions/"+id.String()+"/cancellation", M{"reason": "busy"}).want(200)
	}
	missed := p.session(order, p.openSlot(physio, 96*hours))
	p.ahead = 97 * hours
	p.put(desk, "/api/therapy-sessions/"+missed.String()+"/absence", nil).want(200)
	p.check(p.hears(p.doctor, "session.cancelled_repeatedly") == 0 && p.hears(p.doctor, "session.missed_repeatedly") == 0, "mixed statuses alerted the doctor")
	p.check(p.openCalls(calltask.KindAskWhyCancelled) == 0, "mixed statuses asked the reception to call")
}

func TestASessionMovesToASlotOfTheTherapist(t *testing.T) {
	p := treatWithNumbers(t)
	p.approved(p.technique("Tập ngồi"))
	physio := p.therapist("physical")
	p.assign(physio, "physical")
	order := p.order("therapy")
	id := p.session(order, p.openSlot(physio, 48*hours))
	own, foreign := p.openSlot(physio, 72*hours), p.openSlot(p.therapist("physical"), 72*hours)
	url := "/api/therapy-sessions/" + id.String()
	p.patch(p.account, url, at(own)).refused("wrong_state")
	p.db.TherapyOrder.UpdateOneID(order).SetStatus(therapyorder.StatusAssigned).ExecX(ctx)
	p.patch(p.account, url, at(foreign)).want(422)
	p.patch(p.account, url, at(own)).want(200).is("session.id", id)
	old := p.db.TherapySession.GetX(ctx, *p.db.TherapySession.GetX(ctx, id).ReplacesSessionID)
	p.check(*old.CancelReason == "rescheduled", "the old time wasn't kept")
}

// Too close to the visit for the application, "another day" still has to reach the reception.
func TestAskingForAnotherDayAtTheLastMinuteBecomesACall(t *testing.T) {
	p := treatWithNumbers(t)
	desk, covering := p.person(deskMay...), p.app.doctor()
	slot := p.openSlot(p.doctor, 20*hours)
	id := p.book(slot)
	p.openSlotAt(covering, slot.StartsAt)
	later := p.openSlot(p.doctor, 44*hours)

	p.put(desk, visitPath(id, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)
	p.check(p.openCalls(calltask.KindChooseDay) == 1, "nobody phones the patient")
	p.put(p.account, visitPath(id, "/patient-choice"), M{"choice": "reschedule"}).want(200)
	p.check(p.openCalls(calltask.KindChooseDay) == 0 && p.openCalls(calltask.KindRebook) == 1, "the reception doesn't know")
	p.patch(p.account, visitPath(id, ""), at(later)).refused("too_late")

	// The covering doctor hears that they aren't needed any more.
	told := len(p.told(covering))
	p.patch(desk, visitPath(id, ""), at(later)).want(200)
	p.check(p.openCalls(calltask.KindRebook) == 0 && len(p.told(covering)) == told+1, "the change stayed half done")
}

func TestTheReceptionPhonesAboutACancelledWeek(t *testing.T) {
	p := treatWithNumbers(t)
	p.db.Patient.UpdateOneID(p.patient.ID).ClearAccountID().ExecX(ctx)
	id := p.post(p.doctor, "/api/visits", p.newVisit(M{"planned_week": p.dayIn(40)})).want(201).id("visit.id")
	p.check(p.openCalls(calltask.KindTellChange) == 0, "phoned about a week without a time")
	p.put(p.doctor, visitPath(id, "/cancellation"), M{"reason": "clinic_problem"}).want(200)
	p.check(p.openCalls(calltask.KindTellChange) == 1, "nobody phones the patient")
}

func TestAnUnknownEpisodeIsNotFound(t *testing.T) {
	p := treatWithNumbers(t)
	p.post(p.doctor, "/api/visits", p.newVisit(M{"planned_week": p.dayIn(40), "episode_id": uuid.New()})).want(404)
	other := p.app.treat()
	p.post(p.doctor, "/api/visits", p.newVisit(M{"planned_week": p.dayIn(40), "episode_id": other.episode})).want(422)
}

func TestTheSameCallIsAskedForOnce(t *testing.T) {
	p := newApp(t).treat()
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			for _, about := range []care.About{{}, {EpisodeID: p.episode}} {
				if err := p.clinic.AskToCall(ctx, p.db, p.patient.ID, calltask.KindTellChange, about); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	p.check(p.openCalls(calltask.KindTellChange) == 2, "the same call is open twice")
}

func TestSessionsAreListedForTheReceptionAndTheirTherapist(t *testing.T) {
	p := treatWithNumbers(t)
	physio, other, desk := p.therapist("physical"), p.therapist("physical"), p.person(deskMay...)
	p.assign(physio, "physical")
	slot := p.openSlot(physio, 48*hours)
	id := p.session(p.order("assessment"), slot)
	day := care.DateOf(slot.StartsAt).Format(time.DateOnly)
	url := "/api/therapy-sessions?from=" + day + "&to=" + day

	for _, who := range []person{physio, desk} {
		p.get(who, url).want(200).has("sessions", 1).is("sessions.0.id", id).is("sessions.0.therapist.id", physio.id)
	}
	p.get(other, url).want(200).has("sessions", 0)
	p.get(p.account, url).want(403)

	// Access ends with the assignment.
	p.db.Assignment.Update().Where(assignment.TherapistIDEQ(physio.id)).SetEndedAt(p.clinic.Now()).ExecX(ctx)
	p.get(physio, url).want(200).has("sessions", 0)
}

func TestThePatientSeesThatTheyStillHaveToChoose(t *testing.T) {
	p := treatWithNumbers(t)
	desk, covering := p.person(deskMay...), p.app.doctor()
	slot := p.openSlot(p.doctor, 72*hours)
	id := p.book(slot)
	p.openSlotAt(covering, slot.StartsAt)
	p.get(p.account, "/api/me/appointments").want(200).is("appointments.0.may_choose", false)
	p.put(desk, visitPath(id, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)
	p.get(p.account, "/api/me/appointments").want(200).is("appointments.0.may_choose", true)
	p.put(p.account, visitPath(id, "/patient-choice"), M{"choice": "keep_day"}).want(200)
	p.get(p.account, "/api/me/appointments").want(200).is("appointments.0.may_choose", false)
}
