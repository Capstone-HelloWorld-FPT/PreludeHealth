package api_test

import (
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/alert"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/features/staffing"
	"preludehealth/backend/internal/platform/rbac"
)

func (a *app) staffing() *staffing.Feature { return &staffing.Feature{Clinic: a.clinic} }

func TestAPatientWhoDoesNotComeIsPhoned(t *testing.T) {
	p := treatWithNumbers(t)
	p.set("missed_sessions_limit", "2")
	desk, physio := p.person(deskMay...), p.therapist("physical")
	p.approved(p.technique("Tập ngồi"))
	p.assign(physio, "physical")
	order := p.order("therapy")
	visitID := p.book(p.openSlot(p.doctor, 24*hours))
	first, second := p.session(order, p.openSlot(physio, 26*hours)), p.session(order, p.openSlot(physio, 28*hours))
	path := func(id uuid.UUID) string { return "/api/therapy-sessions/" + id.String() + "/absence" }

	p.send("PUT", path(first), desk.token, nil).refused("wrong_state")
	p.ahead = 30 * hours
	p.send("PUT", path(first), physio.token, nil).want(403)
	p.put(desk, visitPath(visitID, "/absence"), nil).want(200).is("visit.status", "missed")
	p.put(desk, path(first), nil).want(200).is("session.status", "missed")
	p.check(p.openCalls(calltask.KindRebook) == 2, "nobody phones the patient")
	p.check(p.hears(p.doctor, "session.missed_repeatedly") == 0 && p.openCalls(calltask.KindAskWhyCancelled) == 0, "told too early")
	p.put(desk, path(second), nil).want(200)
	p.check(p.hears(p.doctor, "session.missed_repeatedly") == 1, "the doctor wasn't told")
	p.check(p.hears(p.doctor, "session.cancelled_repeatedly") == 0, "a missed session counted as a cancellation")
	p.check(p.openCalls(calltask.KindAskWhyCancelled) == 1, "the reception was not asked to phone about the run")
}

func TestTheMainDoctorEndsTheTreatment(t *testing.T) {
	p := treatWithNumbers(t)
	desk, head, physio := p.person(registrarMay...), p.person(headMay...), p.therapist("physical")
	p.sendRoadmapChange()
	p.db.Assignment.Update().Where(assignment.TherapistIDNotNil()).SetTherapistID(physio.id).ExecX(ctx)
	order := p.order("therapy")
	p.db.TherapyOrder.UpdateOneID(order).SetStatus(therapyorder.StatusAssigned).ExecX(ctx)
	visitID := p.book(p.openSlot(p.doctor, 48*hours))
	session := p.session(order, p.openSlot(physio, 72*hours))
	waiting := p.order("assessment")

	path := p.path("/closure")
	p.put(p.doctor, p.path("/closure"), M{"reason": "completed", "summary": "Tự đi 50 m"}).want(422)
	closing := M{"reason": "completed", "summary": "Tự đi 50 m", "follow_up_on": p.dayIn(30), "checklist": wholeChecklist()}
	p.send("PUT", path, desk.token, closing).want(403)
	p.send("PUT", path, physio.token, closing).want(403)
	p.send("PUT", path, p.doctor.token, M{"reason": "completed", "summary": " "}).want(422)

	alert := p.post(p.doctor, p.path("/alerts"), M{"client_key": uuid.New(), "symptoms": []string{"pain"}}).want(201).id("alert.id")
	p.send("PUT", path, p.doctor.token, closing).refused("alert_open")
	p.db.Alert.UpdateOneID(alert).SetClosedAt(p.clinic.Now()).ExecX(ctx)
	p.db.Visit.UpdateOneID(visitID).SetStatus(visit.StatusCheckedIn).ExecX(ctx)
	p.send("PUT", path, p.doctor.token, closing).refused("wrong_state")
	p.db.Visit.UpdateOneID(visitID).SetStatus(visit.StatusBooked).ExecX(ctx)

	p.get(head, path).want(200).is("closure", nil)
	// Not put, which sends twice: the doctor has no access any more.
	p.send("PUT", path, p.doctor.token, closing).want(200).is("closure.status", "closed")
	p.check(p.db.Visit.GetX(ctx, visitID).Status == visit.StatusCancelled, "the visit is still booked")
	p.check(p.db.TherapySession.GetX(ctx, session).Status == therapysession.StatusCancelled, "the session is still booked")
	p.check(p.db.TherapyOrder.GetX(ctx, order).Status == therapyorder.StatusCompleted, "the order isn't completed")
	p.check(p.db.TherapyOrder.GetX(ctx, waiting).Status == therapyorder.StatusCancelled, "an order still waits")
	p.check(!p.db.Assignment.Query().Where(assignment.EpisodeIDEQ(p.episode), assignment.EndedAtIsNil()).ExistX(ctx), "somebody still has access")
	p.check(p.logged("episode.closed") == 1, "closing wasn't logged once")
	p.get(p.doctor, path).want(403)
	p.get(head, path).want(200).is("closure.reason", "completed").is("closure.summary", "Tự đi 50 m")

	// They come back: a new treatment, whose doctor reads how the last one ended.
	next := p.app.doctor()
	p.post(desk, "/api/patients/"+p.patient.ID.String()+"/episodes",
		M{"client_key": uuid.New(), "doctor_id": next.id, "condition_code": "I63"}).want(201)
	p.get(next, path).want(200).is("closure.requested_by.id", p.doctor.id)
}

// away has the reception phone in vain on three days.
func (p *treated) away(desk person) {
	p.Helper()
	for range 3 {
		call := p.db.CallTask.Query().Where(calltask.DoneAtIsNil(), calltask.KindEQ(calltask.KindRebook)).OnlyX(ctx).ID
		p.put(desk, "/api/call-tasks/"+call.String()+"/result", M{"result": "Không nghe máy", "outcome": "no_answer"}).want(200)
		// Another day, and another time of day.
		p.ahead += 26 * hours
	}
}

func TestLosingContactTakesCallsANoticeAndAnApproval(t *testing.T) {
	p := treatWithNumbers(t)
	desk, head, physio := p.person(deskMay...), p.person(headMay...), p.therapist("physical")
	p.approved(p.technique("Tập ngồi"))
	p.assign(physio, "physical")
	order := p.order("therapy")
	p.set("contact_attempts_min", "3")
	p.set("contact_attempts_window_days", "7")
	missed := p.session(order, p.openSlot(physio, 26*hours))
	ahead := p.session(order, p.openSlot(physio, 24*30*hours))
	path := p.path("/closure")
	lost := M{"reason": "lost_contact", "summary": "Ngừng đến từ tuần trước"}
	approval := M{"is_approved": true, "note": "Đồng ý"}

	p.put(p.doctor, path, lost).refused("not_phoned_enough")
	p.ahead = 28 * hours
	p.put(desk, "/api/therapy-sessions/"+missed.String()+"/absence", nil).want(200)
	p.away(desk)
	p.check(p.hears(p.doctor, "patient.phoned") == 1, "the doctor doesn't know that nobody answers")
	p.put(p.doctor, path, lost).refused("setting_missing")
	p.set("close_notice_days", "21")
	p.clinic.DaysOff = everyDayWorks{}
	p.put(desk, path, lost).want(403)
	p.put(p.doctor, path, lost).want(200).is("closure.status", "pending").is("closure.due_on", p.dayIn(21))
	p.check(p.db.TherapySession.GetX(ctx, ahead).Status == therapysession.StatusCancelled, "the slot isn't free")
	p.post(desk, "/api/visits", p.newVisit(at(p.openSlot(p.doctor, 24*60*hours)))).refused("closing")
	p.put(head, path+"/decision", approval).refused("closing")
	p.get(head, "/api/episode-closures").want(200).has("closures", 0)

	// They answer the notice: everything goes on, and the reception books them again.
	p.delete(desk, path).want(204)
	p.get(p.doctor, path).want(200).is("closure.status", "withdrawn")
	p.check(p.openCalls(calltask.KindRebook) == 1, "nobody books them again")

	p.away(desk)
	back := p.ahead
	p.ahead += 30 * 24 * hours
	p.put(p.doctor, path, lost).refused("not_phoned_enough")
	p.ahead = back
	p.put(p.doctor, path, lost).want(200)
	p.ahead += 21 * 24 * hours
	p.noError(p.staffing().RemindClosures(ctx))
	p.noError(p.staffing().RemindClosures(ctx))
	p.check(p.hears(head, "episode.closing") == 1, "whoever approves wasn't told once")
	p.get(head, "/api/episode-closures").want(200).has("closures", 1)
	p.put(p.doctor, path+"/decision", approval).want(403)
	unwell := p.reported(alert.LevelUrgent)
	p.put(head, path+"/decision", approval).refused("alert_open")
	p.db.Alert.UpdateOne(unwell).SetClosedAt(p.clinic.Now()).ExecX(ctx)
	p.put(head, path+"/decision", approval).want(200).is("closure.status", "closed").is("closure.decided_by.id", head.id)
}

func TestStoppingEarlyTakesASecondSide(t *testing.T) {
	stopped := M{"reason": "patient_stopped", "summary": "Đã tư vấn"}
	t.Run("the patient signs", func(t *testing.T) {
		p := treatWithNumbers(t)
		p.set("stop_commitment_days", "14")
		p.put(p.doctor, p.path("/closure"), stopped).want(200).is("closure.status", "pending")
		signed := M{"reason": "patient_stopped", "summary": "Đã tư vấn", "is_commitment_signed": true}
		p.send("PUT", p.path("/closure"), p.doctor.token, signed).want(200).is("closure.status", "closed")
	})
	t.Run("the doctor stops", func(t *testing.T) {
		p := treatWithNumbers(t)
		p.set("discontinuation_notice_days", "14")
		p.clinic.DaysOff = everyDayWorks{}
		head, path := p.person(headMay...), p.path("/closure")
		stops := M{"reason": "doctor_stopped", "summary": "Không theo chỉ định, đã tư vấn ba lần"}
		p.put(p.doctor, path, stops).want(200).is("closure.due_on", nil)
		p.put(head, path+"/decision", M{"is_approved": true, "note": "Đồng ý"}).want(200).
			is("closure.status", "approved").is("closure.due_on", p.dayIn(14))
		p.put(p.doctor, path, stops).refused("closing")
		p.ahead = 14 * 24 * hours
		p.send("PUT", path, p.doctor.token, stops).want(200).is("closure.status", "closed")
	})
	t.Run("rejected", func(t *testing.T) {
		p := treatWithNumbers(t)
		head, path := p.person(headMay...), p.path("/closure")
		p.put(p.doctor, path, M{"reason": "doctor_stopped", "summary": "Không theo chỉ định"}).want(200)
		p.put(head, path+"/decision", M{"is_approved": false, "note": "Tư vấn lại"}).want(200).is("closure.status", "rejected")
		p.check(p.hears(p.doctor, "episode_closure.rejected") == 1, "the doctor wasn't told")
	})
}

func TestTheOnlyOneWhoApprovesMayBeTheMainDoctor(t *testing.T) {
	p := treatWithNumbers(t)
	p.allow(p.doctor, rbac.ClosuresDecide)
	other, path := p.person(headMay...), p.path("/closure")
	p.put(p.doctor, path, M{"reason": "doctor_stopped", "summary": "Không theo chỉ định"}).want(200)
	approval := M{"is_approved": false, "note": "Tư vấn lại"}
	p.put(p.doctor, path+"/decision", approval).want(403)
	p.takeAwayPermissions(other)
	p.put(p.doctor, path+"/decision", approval).want(200)
	p.check(p.logged("episode_closure.decided_by_doctor") == 1, "the self-approval isn't in the log")
}

func TestANewConditionStartsANewTreatmentAtOnce(t *testing.T) {
	p := treatWithNumbers(t)
	p.put(p.doctor, p.path("/closure"), M{"reason": "condition_changed", "summary": "Vừa phẫu thuật"}).want(200)
	next := p.db.TreatmentEpisode.Query().Where(treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted)).OnlyX(ctx)
	p.check(next.ID != p.episode && next.ConditionCode == "I63", "there is no new treatment")
	p.episode = next.ID
	p.wantMainDoctor(p.doctor)
}

func TestAHospitalStayStopsTheTreatmentUntilTheNextExamination(t *testing.T) {
	p := treatWithNumbers(t)
	desk, physio := p.person(deskMay...), p.therapist("physical")
	p.approved(p.technique("Tập ngồi"))
	p.assign(physio, "physical")
	order := p.order("therapy")
	ahead := p.session(order, p.openSlot(physio, 26*hours))
	p.db.TherapyOrder.UpdateOneID(order).SetStatus(therapyorder.StatusAssigned).ExecX(ctx)

	p.send("PUT", p.path("/hospital-stay"), desk.token, nil).want(403)
	p.put(p.doctor, p.path("/closure"), M{"reason": "doctor_stopped", "summary": "Không theo chỉ định"}).want(200)
	p.put(p.doctor, p.path("/hospital-stay"), nil).want(204)
	p.check(p.db.TherapySession.GetX(ctx, ahead).Status == therapysession.StatusCancelled, "the session is still booked")
	p.get(p.doctor, p.path("/closure")).want(200).is("closure.status", "withdrawn")
	slot := p.openSlot(physio, 50*hours)
	booking := M{"client_key": uuid.New(), "order_id": order, "shift_id": slot.ShiftID, "starts_at": slot.StartsAt}
	p.post(desk, "/api/therapy-sessions", booking).refused("wrong_state")
	p.post(desk, "/api/visits", p.newVisit(at(p.openSlot(p.doctor, 30*hours)))).want(201)

	p.post(p.doctor, p.path("/examinations"), p.examination(nil)).want(201)
	p.check(p.db.TreatmentEpisode.GetX(ctx, p.episode).HospitalizedAt != nil, "it ended without a decision")
	p.post(p.doctor, p.path("/examinations"), p.examination(M{"outpatient_fitness": fitness(nil)})).want(201)
	p.check(p.db.TreatmentEpisode.GetX(ctx, p.episode).HospitalizedAt == nil, "it goes on")
	p.post(desk, "/api/therapy-sessions", booking).want(201)
}

func (t *treated) reported(level alert.Level) *ent.Alert {
	return t.db.Alert.Create().SetEpisodeID(t.episode).SetLevel(level).SetSymptoms([]string{"pain"}).SetReportedBy(t.doctor.id).
		SetReportedAt(t.clinic.Now()).SetCreatedAt(t.clinic.Now()).SaveX(ctx)
}

// wholeChecklist answers every item of the completed checklist, one of them missing.
func wholeChecklist() []M {
	out := []M{{"item": "final_assessment", "is_done": false, "missing_reason": "Người bệnh không đến"}}
	for _, item := range []string{"goals", "home_exercises", "caregiver", "fast_113", "follow_up"} {
		out = append(out, M{"item": item, "is_done": true})
	}
	return out
}
