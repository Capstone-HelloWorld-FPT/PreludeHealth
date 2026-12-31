package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func shiftPath(id uuid.UUID) string { return "/api/shifts/" + id.String() }

func TestClosingAShiftKeepsItsBookingsAndAsksForNewTimes(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk, assigner := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage), p.person(rbac.AppointmentsCoversAssign)
	covering, physio := p.app.doctor(), p.therapist("physical")
	p.db.TherapistSkill.Create().SetTherapistID(p.doctor.id).SetSkill("physical").ExecX(ctx)

	start := care.StartOf(p.clinic.Today().AddDate(0, 0, 3)).Add(8 * hours)
	first := p.openSlotAt(p.doctor, start)
	p.db.Shift.UpdateOneID(first.ShiftID).SetEndsAt(start.Add(90 * time.Minute)).ExecX(ctx)
	second, third := first, first
	second.StartsAt, second.EndsAt = first.EndsAt, first.EndsAt.Add(30*time.Minute)
	third.StartsAt, third.EndsAt = second.EndsAt, second.EndsAt.Add(30*time.Minute)
	covered, uncovered := p.book(first), p.book(second)
	session := p.session(p.order("assessment"), third)

	p.openSlotAt(covering, first.StartsAt)
	p.openSlotAt(covering, second.StartsAt)
	p.openSlotAt(physio, third.StartsAt)
	p.openSlotAt(p.therapist("speech"), third.StartsAt)
	noRegistration := p.app.doctor()
	p.openSlotAt(noRegistration, second.StartsAt)
	p.db.PracticeRegistration.Update().Where(practiceregistration.AccountIDEQ(noRegistration.id)).ClearCompletedOn().ExecX(ctx)
	p.put(assigner, visitPath(covered, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)

	path := shiftPath(first.ShiftID)
	list := path + "/affected-bookings"
	p.get(closer, list).want(403)
	p.delete(desk, path+"?keep_bookings=true").want(403)
	p.delete(assigner, path+"?keep_bookings=true").want(403)
	p.delete(closer, path).refused("shift_booked")
	p.check(p.openCalls(calltask.KindRebook) == 0, "a refused closure asked for new times")

	p.get(desk, list).want(200).has("bookings", 2)
	p.delete(closer, path+"?keep_bookings=true").want(204)
	p.delete(closer, path+"?keep_bookings=true").want(204)
	p.check(p.db.Shift.GetX(ctx, first.ShiftID).CancelledAt != nil && p.logged("shift.cancelled") == 1, "the shift did not close once")
	for _, id := range []uuid.UUID{covered, uncovered} {
		v := p.db.Visit.GetX(ctx, id)
		p.check(v.Status == visit.StatusBooked && v.DoctorID == p.doctor.id && *v.ShiftID == first.ShiftID, "a visit changed")
	}
	s := p.db.TherapySession.GetX(ctx, session)
	p.check(s.Status == therapysession.StatusBooked && s.ShiftID == first.ShiftID && s.StartsAt.Equal(third.StartsAt), "the session changed")
	p.check(p.openCalls(calltask.KindRebook) == 2, "the reception did not get exactly two calls")
	p.check(p.db.CallTask.Query().Where(calltask.KindEQ(calltask.KindRebook), calltask.VisitIDEQ(uncovered)).ExistX(ctx), "the visit has no call")
	p.check(p.db.CallTask.Query().Where(calltask.KindEQ(calltask.KindRebook), calltask.TherapySessionIDEQ(session)).ExistX(ctx), "the session has no call")

	listed := p.get(assigner, list).want(200).has("bookings", 2).
		is("bookings.0.kind", "visit").is("bookings.0.id", uncovered).is("bookings.0.patient.id", p.patient.ID).
		has("bookings.0.possible_covers", 1).is("bookings.0.possible_covers.0.id", covering.id).
		is("bookings.1.kind", "therapy_session").is("bookings.1.id", session).is("bookings.1.patient.id", p.patient.ID).
		has("bookings.1.possible_covers", 1).is("bookings.1.possible_covers.0.id", physio.id)
	for field, want := range map[string]time.Time{"starts_at": second.StartsAt, "ends_at": second.EndsAt} {
		got, err := time.Parse(time.RFC3339, listed.get("bookings.0."+field).(string))
		p.noError(err)
		p.check(got.Equal(want), "the listed booking has the wrong "+field)
	}
	p.allow(p.account, rbac.AppointmentsManage)
	p.get(p.account, list).want(200).has("bookings", 0)
	rootID, token := p.signUp(superAdmin)
	p.get(person{rootID, token}, list).want(200).has("bookings", 2)
	p.check(p.logged("record.viewed") == 1, "opening the list was not logged")

	day := care.DateOf(first.StartsAt).Format(time.DateOnly)
	p.get(desk, "/api/visits?from="+day+"&to="+day).want(200).has("visits", 2)
	p.get(desk, "/api/therapy-sessions?from="+day+"&to="+day).want(200).has("sessions", 1)
	p.post(p.doctor, "/api/visits", p.newVisit(at(first))).refused("shift_not_confirmed")
	p.db.TherapyOrder.UpdateOneID(s.OrderID).SetStatus(therapyorder.StatusAssigned).ExecX(ctx)
	p.post(desk, "/api/therapy-sessions", M{
		"client_key": uuid.New(), "order_id": s.OrderID, "shift_id": third.ShiftID, "starts_at": third.StartsAt,
	}).refused("shift_not_confirmed")
	p.put(assigner, visitPath(uncovered, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)
	p.check(p.openCalls(calltask.KindRebook) == 1, "the covered visit still needs a call")
	p.put(desk, "/api/therapy-sessions/"+session.String()+"/cancellation", M{"reason": "clinic_problem"}).
		want(200).is("session.status", "cancelled")
	p.check(p.openCalls(calltask.KindRebook) == 0, "the cancelled session still needs a call")
}

func TestClosingTheCoveringShiftFindsTheVisit(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk, covering := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage), p.app.doctor()
	slot := p.openSlot(p.doctor, 72*hours)
	other := p.openSlotAt(covering, slot.StartsAt)
	id := p.book(slot)
	p.put(desk, visitPath(id, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)
	p.delete(closer, shiftPath(slot.ShiftID)).want(204)
	p.check(p.openCalls(calltask.KindRebook) == 0, "a covered visit was sent for rebooking")

	path := shiftPath(other.ShiftID)
	p.get(desk, path+"/affected-bookings").want(200).has("bookings", 1).
		is("bookings.0.id", id).has("bookings.0.possible_covers", 0)
	p.delete(closer, path).refused("shift_booked")
	p.ahead = time.Until(slot.StartsAt)
	p.put(desk, visitPath(id, "/check-in"), nil).want(200).is("visit.status", "checked_in")
	p.delete(closer, path+"?keep_bookings=true").want(409).is("code", "shift_booked").
		is("detail", "Người bệnh đang có mặt. Hãy kết thúc lịch khám hoặc buổi tập trước khi đóng ca.")
	p.check(p.db.Shift.GetX(ctx, other.ShiftID).CancelledAt == nil, "the covering shift closed during a visit")
}

func TestClosingTheCoveringShiftMakesTheVisitUncovered(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk, covering := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage), p.app.doctor()
	slot := p.openSlot(p.doctor, 72*hours)
	coverShift := p.openSlotAt(covering, slot.StartsAt)
	id := p.book(slot)
	p.put(desk, visitPath(id, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)
	p.delete(closer, shiftPath(coverShift.ShiftID)+"?keep_bookings=true").want(204)

	call := p.db.CallTask.Query().Where(calltask.KindEQ(calltask.KindRebook), calltask.VisitIDEQ(id), calltask.DoneAtIsNil()).OnlyIDX(ctx)
	p.put(desk, "/api/call-tasks/"+call.String()+"/result", M{"outcome": "reached", "result": "Đã liên lạc"}).want(200)
	path := shiftPath(slot.ShiftID)
	p.delete(closer, path).refused("shift_booked")
	p.get(desk, path+"/affected-bookings").want(200).has("bookings", 1).is("bookings.0.id", id)
	p.check(p.db.Shift.GetX(ctx, slot.ShiftID).CancelledAt == nil, "the original shift closed")
	v := p.db.Visit.GetX(ctx, id)
	p.check(v.CoveringDoctorID == nil && v.PatientChoice == nil && v.Status == visit.StatusBooked &&
		*v.ShiftID == slot.ShiftID && v.DoctorID == p.doctor.id, "closing changed more than the cover")
	log := p.db.AccessLog.Query().Where(accesslog.ActionEQ("visit.cover_ended"), accesslog.EntityIDEQ(id.String())).OnlyX(ctx)
	p.check(*log.AccountID == closer.id && *log.PatientID == p.patient.ID && *log.EpisodeID == p.episode, "the cover audit entry is incomplete")
}

func TestClosingTheCoveringShiftListsTheVisitUnderAnAlreadyClosedShift(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk, covering := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage), p.app.doctor()
	slot := p.openSlot(p.doctor, 72*hours)
	coverShift := p.openSlotAt(covering, slot.StartsAt)
	id := p.book(slot)
	p.put(desk, visitPath(id, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)
	p.db.CallTask.Create().SetPatientID(p.patient.ID).SetVisitID(id).SetKind(calltask.KindChooseDay).ExecX(ctx)

	path := shiftPath(slot.ShiftID)
	p.delete(closer, path).want(204)
	p.get(desk, path+"/affected-bookings").want(200).has("bookings", 0)
	p.delete(closer, shiftPath(coverShift.ShiftID)+"?keep_bookings=true").want(204)
	p.get(desk, path+"/affected-bookings").want(200).has("bookings", 1).is("bookings.0.id", id)
	p.check(p.openCalls(calltask.KindRebook) == 1, "the uncovered visit has no rebook call")
	p.check(p.openCalls(calltask.KindChooseDay) == 0, "the patient is still asked to choose a covering doctor who is gone")
}

func TestKeepingTheVisitDayAfterClosingTheCoveringShiftNeedsANewCover(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk, covering := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage), p.app.doctor()
	slot := p.openSlot(p.doctor, 72*hours)
	coverShift := p.openSlotAt(covering, slot.StartsAt)
	id := p.book(slot)
	cover, choice := visitPath(id, "/covering-doctor"), visitPath(id, "/patient-choice")
	p.put(desk, cover, M{"doctor_id": covering.id}).want(200)
	p.delete(closer, shiftPath(coverShift.ShiftID)+"?keep_bookings=true").want(204)

	openRebook := p.db.CallTask.Query().Where(calltask.KindEQ(calltask.KindRebook), calltask.VisitIDEQ(id), calltask.DoneAtIsNil())
	call := openRebook.Clone().OnlyIDX(ctx)
	p.put(p.account, choice, M{"choice": "keep_day"}).refused("wrong_state")
	p.put(desk, cover, M{"doctor_id": covering.id}).refused("shift_not_confirmed")
	p.check(openRebook.Clone().OnlyIDX(ctx) == call, "refusing the cover changed the open call")

	p.openSlotAt(covering, slot.StartsAt)
	p.put(desk, cover, M{"doctor_id": covering.id}).want(200).
		is("visit.covering_doctor.id", covering.id).is("visit.patient_choice", "waiting")
	p.check(p.db.CallTask.GetX(ctx, call).DoneAt != nil, "assigning the cover left the rebook call open")
	p.put(p.account, choice, M{"choice": "keep_day"}).want(200).is("visit.patient_choice", "keep_day")
}

func TestClosingTheCoveringShiftClearsTheSessionCover(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage)
	physio, covering := p.therapist("physical"), p.therapist("physical")
	slot := p.openSlot(physio, 72*hours)
	coverShift := p.openSlotAt(covering, slot.StartsAt)
	id := p.session(p.order("assessment"), slot)
	p.db.TherapySession.UpdateOneID(id).SetCoveringTherapistID(covering.id).ExecX(ctx)

	p.delete(closer, shiftPath(coverShift.ShiftID)+"?keep_bookings=true").want(204)
	p.get(desk, shiftPath(slot.ShiftID)+"/affected-bookings").want(200).has("bookings", 1).is("bookings.0.id", id)
	s := p.db.TherapySession.GetX(ctx, id)
	p.check(s.CoveringTherapistID == nil && s.TherapistID == physio.id && s.ShiftID == slot.ShiftID &&
		s.Status == therapysession.StatusBooked && s.StartsAt.Equal(slot.StartsAt), "closing changed more than the cover")
	p.check(p.db.CallTask.Query().Where(calltask.TherapySessionIDEQ(id), calltask.KindEQ(calltask.KindRebook),
		calltask.DoneAtIsNil()).CountX(ctx) == 1, "the uncovered session has no rebook call")
	log := p.db.AccessLog.Query().Where(accesslog.ActionEQ("therapy_session.cover_ended"), accesslog.EntityIDEQ(id.String())).OnlyX(ctx)
	p.check(*log.AccountID == closer.id && *log.PatientID == p.patient.ID && *log.EpisodeID == p.episode, "the cover audit entry is incomplete")
}

func TestClosingAnAbsentCliniciansShiftWhileTheCoverHasCheckedInBookings(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage)
	covering, physio, coverPhysio := p.app.doctor(), p.therapist("physical"), p.therapist("physical")
	start := care.StartOf(p.clinic.Today().AddDate(0, 0, 3)).Add(8 * hours)
	visitSlot, sessionSlot := p.openSlotAt(p.doctor, start), p.openSlotAt(physio, start.Add(hours))
	p.openSlotAt(covering, visitSlot.StartsAt)
	p.openSlotAt(coverPhysio, sessionSlot.StartsAt)
	id, session := p.book(visitSlot), p.session(p.order("assessment"), sessionSlot)
	p.put(desk, visitPath(id, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)
	p.db.TherapySession.UpdateOneID(session).SetCoveringTherapistID(coverPhysio.id).ExecX(ctx)

	p.ahead = time.Until(start)
	p.put(desk, visitPath(id, "/check-in"), nil).want(200).is("visit.status", "checked_in")
	p.put(desk, "/api/therapy-sessions/"+session.String()+"/check-in", nil).want(200).is("session.status", "checked_in")
	p.delete(closer, shiftPath(visitSlot.ShiftID)).want(204)
	p.delete(closer, shiftPath(sessionSlot.ShiftID)).want(204)
	p.check(p.db.Visit.GetX(ctx, id).Status == visit.StatusCheckedIn, "closing changed the visit")
	p.check(p.db.TherapySession.GetX(ctx, session).Status == therapysession.StatusCheckedIn, "closing changed the session")
	p.check(p.openCalls(calltask.KindRebook) == 0, "a checked-in booking was sent for rebooking")
}

func TestClosingAShiftRefusesWhileThePatientIsHere(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage)
	slot := p.openSlot(p.doctor, 72*hours)
	id := p.book(slot)
	p.ahead = time.Until(slot.StartsAt)
	p.put(desk, visitPath(id, "/check-in"), nil).want(200)
	path := shiftPath(slot.ShiftID)
	p.delete(closer, path).refused("shift_booked")
	p.delete(closer, path+"?keep_bookings=true").refused("shift_booked")
	p.check(p.db.Shift.GetX(ctx, slot.ShiftID).CancelledAt == nil && p.openCalls(calltask.KindRebook) == 0, "the shift closed or asked for new times")
}

func TestMovingOutOfAClosedShiftDoesNotOfferItsSlot(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage)
	old, next := p.openSlot(p.doctor, 72*hours), p.openSlot(p.doctor, 96*hours)
	id := p.book(old)
	p.treatBy(p.doctor).waitForVisit(1, 5)
	p.delete(closer, shiftPath(old.ShiftID)+"?keep_bookings=true").want(204)
	// A replacement shift at the same time does not reopen the original slot.
	p.openSlotAt(p.doctor, old.StartsAt)
	p.patch(desk, visitPath(id, ""), at(next)).want(200).is("visit.id", id).is("visit.status", "booked")
	p.check(p.openCalls(calltask.KindSlotFree) == 0, "the closed shift's old slot was offered")
	p.check(p.openCalls(calltask.KindRebook) == 0, "the moved visit still needs a call")
}

func TestClosingAShiftWhileAVisitMoves(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage)
	old, next := p.openSlot(p.doctor, 72*hours), p.openSlot(p.doctor, 96*hours)
	id := p.book(old)

	deadline, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	block, err := p.sql.BeginTx(deadline, nil)
	p.noError(err)
	defer func() { _ = block.Rollback() }()
	_, err = block.ExecContext(deadline, "SELECT id FROM shifts WHERE id = $1 FOR UPDATE", next.ShiftID)
	p.noError(err)

	moved, closed := make(chan response, 1), make(chan response, 1)
	go func() { moved <- p.patch(desk, visitPath(id, ""), at(next)) }()
	p.waitForBookingLocks(deadline, `SELECT %FROM "shifts"%FOR %UPDATE%`, 1)
	go func() { closed <- p.delete(closer, shiftPath(old.ShiftID)+"?keep_bookings=true") }()
	p.waitForBookingLocks(deadline, `SELECT %FROM "treatment_episodes"%FOR %UPDATE%`, 1)
	p.noError(block.Commit())

	for result, status := range map[chan response]int{moved: 200, closed: 204} {
		select {
		case r := <-result:
			r.want(status)
		case <-deadline.Done():
			t.Fatal("moving and closing did not finish")
		}
	}
	p.check(*p.db.Visit.GetX(ctx, id).ShiftID == next.ShiftID, "the visit was not moved")
	p.check(p.db.Shift.GetX(ctx, old.ShiftID).CancelledAt != nil, "the old shift is still open")
	p.check(p.openCalls(calltask.KindRebook) == 0, "closing used the old booking list")
}

func TestClosingAShiftWhileReceptionRetriesARebookCall(t *testing.T) {
	p := treatWithNumbers(t)
	closer, desk, covering := p.person(rbac.ClinicShiftsManage), p.person(rbac.AppointmentsManage), p.app.doctor()
	slot := p.openSlot(p.doctor, 72*hours)
	coverShift := p.openSlotAt(covering, slot.StartsAt)
	id := p.book(slot)
	p.put(desk, visitPath(id, "/covering-doctor"), M{"doctor_id": covering.id}).want(200)
	call := p.db.CallTask.Create().SetPatientID(p.patient.ID).SetVisitID(id).
		SetKind(calltask.KindRebook).SaveX(ctx)

	deadline, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// Pause closing after it locks the visit, and pause the retried call before it can commit.
	_, err := p.sql.ExecContext(deadline, `
		CREATE FUNCTION pause_rebook() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM pg_advisory_xact_lock(1);
			RETURN NEW;
		END;
		$$;
		CREATE TRIGGER zz_pause_rebook AFTER INSERT ON call_tasks
		FOR EACH ROW WHEN (NEW.kind = 'rebook') EXECUTE FUNCTION pause_rebook();
	`)
	p.noError(err)
	shiftGate, err := p.sql.BeginTx(deadline, nil)
	p.noError(err)
	defer func() { _ = shiftGate.Rollback() }()
	_, err = shiftGate.ExecContext(deadline, "SELECT id FROM shifts WHERE id = $1 FOR UPDATE", coverShift.ShiftID)
	p.noError(err)
	callGate, err := p.sql.BeginTx(deadline, nil)
	p.noError(err)
	defer func() { _ = callGate.Rollback() }()
	_, err = callGate.ExecContext(deadline, "SELECT pg_advisory_xact_lock(1)")
	p.noError(err)

	closed, phoned := make(chan response, 1), make(chan response, 1)
	go func() { closed <- p.delete(closer, shiftPath(coverShift.ShiftID)+"?keep_bookings=true") }()
	p.waitForBookingLocks(deadline, `SELECT %FROM "shifts"%FOR %UPDATE%`, 1)
	go func() {
		phoned <- p.send("PUT", "/api/call-tasks/"+call.ID.String()+"/result", desk.token,
			M{"outcome": "no_answer", "result": "Không nghe máy"})
	}()

	const insert = `INSERT INTO "call_tasks"%`
	p.waitForBookingLocks(deadline, insert, 1)
	p.noError(shiftGate.Commit())
	p.waitForBookingLocks(deadline, insert, 2)
	p.noError(callGate.Commit())

	for result, status := range map[chan response]int{phoned: 200, closed: 204} {
		select {
		case r := <-result:
			r.want(status)
		case <-deadline.Done():
			t.Fatal("closing and retrying the call did not finish")
		}
	}
	p.check(p.db.Visit.GetX(ctx, id).CoveringDoctorID == nil, "the cover is still assigned")
	p.check(p.db.CallTask.GetX(ctx, call.ID).DoneAt != nil, "the first call is still open")
	p.check(p.db.CallTask.Query().Where(calltask.VisitIDEQ(id), calltask.KindEQ(calltask.KindRebook),
		calltask.DoneAtIsNil()).CountX(ctx) == 1, "there should be one open call for the visit")
}

func (p *app) waitForBookingLocks(ctx context.Context, query string, count int) {
	p.Helper()
	for {
		var waiting int
		err := p.sql.QueryRowContext(ctx, `SELECT count(*)
			FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
			AND query LIKE $1
		`, query).Scan(&waiting)
		p.noError(err)
		if waiting >= count {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}
