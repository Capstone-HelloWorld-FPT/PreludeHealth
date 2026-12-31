package api_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/notification"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/features/staffing"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func newOrder(kind string) M {
	return M{"client_key": uuid.New(), "kind": kind, "skill": "physical", "session_count": 10}
}

func (t *treated) order(kind string) uuid.UUID {
	t.Helper()
	return t.post(t.doctor, t.path("/therapy-orders"), newOrder(kind)).want(201).id("order.id")
}

func orderPath(id uuid.UUID, rest string) string { return "/api/therapy-orders/" + id.String() + rest }

// session books a session directly, whatever the rules of booking say.
func (t *treated) session(order uuid.UUID, slot care.Slot) uuid.UUID {
	isAssessmentOnly := t.db.TherapyOrder.GetX(ctx, order).Kind == therapyorder.KindAssessment
	return t.db.TherapySession.Create().SetEpisodeID(t.episode).SetOrderID(order).SetTherapistID(slot.AccountID).
		SetIsAssessmentOnly(isAssessmentOnly).SetShiftID(slot.ShiftID).SetStartsAt(slot.StartsAt).SetEndsAt(slot.EndsAt).SetCreatedBy(t.doctor.id).SaveX(ctx).ID
}

func TestTherapyWaitsForAnApprovedRoadmap(t *testing.T) {
	p := newApp(t).treat()
	desk, url := p.person(deskMay...), p.path("/therapy-orders")
	p.post(desk, url, newOrder("therapy")).want(403)
	p.post(p.doctor, url, newOrder("therapy")).refused("roadmap_not_approved")
	p.order("assessment")
	p.approved(p.technique("Tập ngồi"))
	body := newOrder("therapy")
	first := p.post(p.doctor, url, body).want(201).is("order.status", "waiting")
	p.check(p.post(p.doctor, url, body).want(201).Body.String() == first.Body.String(), "sending it again ordered twice")
	// Nobody works yet, so the doctor hears that each order waits.
	p.check(p.hears(p.doctor, "therapy_order.waiting") == 2, "the doctor wasn't told that nobody is free")
	// The same key can't mean something else.
	p.post(p.doctor, p.path("/doctor-change-requests"), body).want(422)

	page := p.get(desk, "/api/therapy-orders?status=waiting&limit=1").want(200).has("orders", 1)
	next := p.get(desk, "/api/therapy-orders?status=waiting&limit=1&cursor="+page.get("next_cursor").(string)).want(200).has("orders", 1)
	p.check(next.get("orders.0.id") != page.get("orders.0.id") && next.get("next_cursor") == nil, "the pages overlap")
	p.get(p.person(), "/api/therapy-orders").want(403)
}

func TestCandidatesHaveTheSkillAndAFreeSlot(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	desk := p.person(deskMay...)
	first, preferred, offDuty, speech := p.therapist("physical"), p.therapist("physical"), p.therapist("physical"), p.therapist("speech")
	for _, who := range []person{first, preferred, speech} {
		p.openSlot(who, 48*hours)
	}
	body := newOrder("therapy")
	body["preferred_therapist_id"] = preferred.id
	id := p.post(p.doctor, p.path("/therapy-orders"), body).want(201).id("order.id")
	p.get(desk, orderPath(id, "/therapist-candidates")).want(200).has("candidates", 2).
		is("candidates.0.therapist.id", preferred.id).is("candidates.1.therapist.id", first.id)
	p.put(desk, orderPath(id, "/therapist"), M{"therapist_id": offDuty.id}).refused("shift_not_confirmed")
	p.put(desk, orderPath(id, "/therapist"), M{"therapist_id": speech.id}).want(422)
}

func TestTheClinicChoosesWhoAssignsTherapists(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	desk, physio := p.person(deskMay...), p.therapist("physical")
	p.openSlot(physio, 48*hours)
	url, body := orderPath(p.order("therapy"), "/therapist"), M{"therapist_id": physio.id}
	p.put(p.doctor, url, body).want(403)
	p.get(p.doctor, "/api/therapy-orders").want(200).is("assigned_by", "receptionist")
	p.set("therapist_assigned_by", `"main_doctor"`)
	p.get(p.doctor, "/api/therapy-orders").want(200).is("assigned_by", "main_doctor")
	p.put(desk, url, body).want(403)
	p.put(p.doctor, url, body).want(200).is("order.status", "assigned").is("order.therapist.id", physio.id)
}

func TestTheTherapistChangesInOneStepAfterTheHandover(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	desk, old, next := p.person(deskMay...), p.therapist("physical"), p.therapist("physical")
	slot := p.openSlot(old, 48*hours)
	p.openSlot(next, 72*hours)
	id := p.order("therapy")
	p.put(desk, orderPath(id, "/therapist"), M{"therapist_id": old.id}).want(200)
	p.put(desk, orderPath(id, "/therapist"), M{"therapist_id": next.id}).refused("already_assigned")
	session := p.session(id, slot)
	// The same therapist has a speech session too, which changing the other skill leaves alone.
	speech := p.db.TherapyOrder.Create().SetEpisodeID(p.episode).SetDoctorID(p.doctor.id).SetKind("therapy").SetSkill("speech").
		SetStatus("assigned").SaveX(ctx)
	p.session(speech.ID, care.Slot{ShiftID: slot.ShiftID, AccountID: old.id, StartsAt: slot.EndsAt, EndsAt: slot.EndsAt.Add(hours)})

	body := M{"client_key": uuid.New(), "therapist_id": next.id, "reason": "KTV nghỉ dài ngày"}
	p.post(desk, orderPath(id, "/therapist-changes"), body).refused("handover_required")
	p.put(old, orderPath(id, "/handover"), M{"handover_note": "Tập đứng còn yếu"}).want(204)
	p.post(desk, orderPath(id, "/therapist-changes"), body).want(201).is("order.therapist.id", next.id)
	p.post(desk, orderPath(id, "/therapist-changes"), body).want(201)

	open := p.db.Assignment.Query().Where(assignment.TherapistIDNotNil(), assignment.EndedAtIsNil()).CountX(ctx)
	p.check(open == 1, "the skill has two therapists")
	// The old therapist is out at once, and the new one reads what they left.
	p.get(old, orderPath(id, "/handover")).want(403)
	p.get(next, orderPath(id, "/handover")).want(200).is("handover_note", "Tập đứng còn yếu")
	// Their booked session isn't dropped: the reception finds it another time.
	p.check(p.db.TherapySession.GetX(ctx, session).Status == "booked", "the session was dropped")
	call := p.db.CallTask.Query().OnlyX(ctx)
	p.check(call.Kind == "rebook" && *call.TherapySessionID == session, "the wrong session is rebooked")
	p.check(p.hears(next, "therapist.assigned") == 1 && p.hears(p.account, "therapist.changed") == 2, "somebody wasn't told")
}

func TestTheMainDoctorAsksForAnotherTherapist(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	desk, otherDoctor := p.person(deskMay...), p.app.doctor()
	old, next := p.therapist("physical"), p.therapist("physical")
	p.openSlot(old, 48*hours)
	p.openSlot(next, 72*hours)

	waiting := p.order("therapy")
	p.put(p.doctor, orderPath(waiting, "/therapist-change-request"), M{"reason": "Cần chuyên môn sâu hơn"}).refused("wrong_state")

	id := p.order("therapy")
	p.put(desk, orderPath(id, "/therapist"), M{"therapist_id": old.id}).want(200)
	// Even with an open assignment for the skill, a waiting order cannot be requested.
	p.put(p.doctor, orderPath(waiting, "/therapist-change-request"), M{"reason": "Cần chuyên môn sâu hơn"}).refused("wrong_state")

	reqURL := orderPath(id, "/therapist-change-request")
	p.put(otherDoctor, reqURL, M{"reason": "Đổi"}).want(403)
	p.put(desk, reqURL, M{"reason": "Đổi"}).want(403)
	p.put(old, reqURL, M{"reason": "Đổi"}).want(403)
	p.put(p.doctor, reqURL, M{"reason": ""}).want(422)
	p.put(p.doctor, reqURL, M{"reason": "   "}).want(422)

	// Main doctor asks: p.put sends the same reason twice and checks no second log or notice.
	reason := "Cần KTV có kinh nghiệm phục hồi tay liệt"
	asked := p.put(p.doctor, reqURL, M{"reason": reason}).want(200)
	asked.is("order.therapist_change_request.reason", reason).is("order.therapist_change_request.requested_by.id", p.doctor.id)
	p.check(asked.get("order.therapist_change_request.requested_at") != nil, "requested_at is missing")
	p.check(p.hears(desk, "therapist.change_requested") == 1, "the reception wasn't told once")
	p.check(p.logged("therapist_change.requested") == 1, "the request wasn't logged once")

	// Neither the notice nor the audit log leaks the patient name or the reason.
	notice := p.db.Notification.Query().Where(notification.AccountIDEQ(desk.id), notification.TypeEQ("therapist.change_requested")).OnlyX(ctx)
	text := notice.Title + " " + notice.Body
	p.check(!strings.Contains(text, "An") && !strings.Contains(text, "Trần") && !strings.Contains(text, reason),
		"notice leaked patient name or reason")
	entry := p.db.AccessLog.Query().Where(accesslog.ActionEQ("therapist_change.requested")).OnlyX(ctx)
	p.check(len(entry.Metadata) == 0 && entry.EntityType != nil && *entry.EntityType == "therapy_order" &&
		entry.EntityID != nil && *entry.EntityID == id.String(), "audit log entry is wrong")

	// Reception and main doctor see the request; the therapist sees null.
	p.get(desk, "/api/therapy-orders?episode_id="+p.episode.String()).want(200).
		is("orders.0.therapist_change_request.reason", reason).
		is("orders.0.therapist_change_request.requested_by.id", p.doctor.id)
	p.get(p.doctor, "/api/therapy-orders?episode_id="+p.episode.String()).want(200).
		is("orders.0.therapist_change_request.reason", reason)
	p.check(p.get(old, "/api/therapy-orders?episode_id="+p.episode.String()).want(200).
		get("orders.0.therapist_change_request") == nil, "the therapist saw the change request")

	// Another reason replaces it, logs again, and tells the reception again.
	updatedReason := "Cần KTV chuyên sâu tập đi"
	p.put(p.doctor, reqURL, M{"reason": updatedReason}).want(200).
		is("order.therapist_change_request.reason", updatedReason)
	p.check(p.hears(desk, "therapist.change_requested") == 2, "the reception wasn't told of the updated reason")
	p.check(p.logged("therapist_change.requested") == 2, "the updated reason wasn't logged")

	// Assessment endpoint also hides the request from the therapist and shows it to the main doctor.
	assessment := p.order("assessment")
	p.put(desk, orderPath(assessment, "/therapist"), M{"therapist_id": old.id}).want(200)
	p.put(p.doctor, orderPath(assessment, "/therapist-change-request"), M{"reason": "Cần người khác lượng giá"}).want(200)
	p.get(p.doctor, orderPath(assessment, "/assessment")).want(200).
		is("assessment.order.therapist_change_request.reason", "Cần người khác lượng giá")
	p.check(p.get(old, orderPath(assessment, "/assessment")).want(200).
		get("assessment.order.therapist_change_request") == nil, "the assessing therapist saw the change request")

	// Changing the therapist ends the request on the open assignment while keeping the old assignment's history.
	p.put(old, orderPath(id, "/handover"), M{"handover_note": "Tập đứng còn yếu"}).want(204)
	changed := p.post(desk, orderPath(id, "/therapist-changes"), M{
		"client_key": uuid.New(), "therapist_id": next.id, "reason": "Đổi theo đề nghị bác sĩ",
	}).want(201).is("order.therapist.id", next.id)
	p.check(changed.get("order.therapist_change_request") == nil, "the new assignment kept the old request")
	listed := p.get(desk, "/api/therapy-orders?episode_id="+p.episode.String()+"&status=assigned").want(200)
	listed.is("orders.0.id", assessment).is("orders.0.therapist_change_request.reason", "Cần người khác lượng giá").
		is("orders.1.id", id)
	p.check(listed.get("orders.1.therapist_change_request") == nil, "the list still shows the ended request")
	ended := p.db.Assignment.Query().Where(
		assignment.EpisodeIDEQ(p.episode), assignment.TherapistIDEQ(old.id), assignment.IsAssessmentOnlyEQ(false), assignment.EndedAtNotNil(),
	).OnlyX(ctx)
	p.check(ended.ChangeRequestReason != nil && *ended.ChangeRequestReason == updatedReason, "the request history was lost")

	// When the main doctor assigns therapists, requesting a change is refused and only the main doctor still sees an open request.
	p.set("therapist_assigned_by", `"main_doctor"`)
	p.put(p.doctor, reqURL, M{"reason": "Muốn đổi tiếp"}).refused("wrong_state")
	afterSwitch := p.get(desk, "/api/therapy-orders?episode_id="+p.episode.String()+"&status=assigned").want(200)
	afterSwitch.is("orders.0.id", assessment)
	p.check(afterSwitch.get("orders.0.therapist_change_request") == nil, "the reception saw the request after switching to main_doctor")
	p.get(p.doctor, "/api/therapy-orders?episode_id="+p.episode.String()+"&status=assigned").want(200).
		is("orders.0.id", assessment).is("orders.0.therapist_change_request.reason", "Cần người khác lượng giá")
}

func TestCancellingAnOrderFreesItsSessions(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	desk, scorer, treating := p.person(deskMay...), p.therapist("physical"), p.therapist("physical")
	p.openSlot(scorer, 48*hours)
	slot := p.openSlot(treating, 48*hours)
	assessment, therapy := p.order("assessment"), p.order("therapy")
	p.put(desk, orderPath(assessment, "/therapist"), M{"therapist_id": scorer.id}).want(200)
	p.put(desk, orderPath(therapy, "/therapist"), M{"therapist_id": treating.id}).want(200)
	session := p.session(therapy, slot)

	p.delete(p.doctor, orderPath(therapy, "")).want(204)
	p.delete(p.doctor, orderPath(therapy, "")).want(204)
	p.check(p.db.TherapyOrder.GetX(ctx, therapy).Status == "cancelled", "the order still runs")
	listed := p.get(p.doctor, "/api/therapy-orders?episode_id="+p.episode.String()).want(200)
	p.check(listed.get("orders.0.assigned_at") != nil && listed.get("orders.0.ended_at") != nil &&
		listed.get("orders.1.ended_at") == nil, "the times of the actions are wrong")
	listed.is("orders.0.doctor.id", p.doctor.id)
	cancelled := p.db.TherapySession.GetX(ctx, session)
	p.check(cancelled.Status == "cancelled" && *cancelled.CancelReason == "treatment_stopped", "the session still stands")
	p.check(p.hears(treating, "booking.cancelled") == 1 && p.hears(p.account, "session.changed") == 1, "somebody wasn't told once")
	// Whoever only scores the patient keeps their own part.
	p.get(treating, orderPath(therapy, "/handover")).want(403)
	p.get(scorer, orderPath(assessment, "/handover")).want(200)
}

func TestTheDoctorHearsOnceAboutAnOrderThatWaitsTooLong(t *testing.T) {
	p := newApp(t).treat()
	p.clinic.DaysOff = everyDayWorks{}
	p.order("assessment")
	remind := func() int {
		p.noError((&staffing.Feature{Clinic: p.clinic}).RemindWaiting(ctx))
		return p.hears(p.doctor, "therapy_order.waiting")
	}
	p.ahead = 4 * 24 * hours
	p.check(remind() == 1, "reminded without the clinic's number")
	p.set("waitlist_days", "3")
	p.check(remind() == 2 && remind() == 2, "not reminded once")
}

// doctorChange is a request for another main doctor.
type doctorChange struct {
	*treated
	desk, head, next person
	url              string
}

func (t *treated) askForDoctor() *doctorChange {
	t.Helper()
	c := &doctorChange{treated: t, desk: t.person(deskMay...), head: t.person(headMay...), next: t.app.doctor()}
	id := t.post(c.desk, t.path("/doctor-change-requests"), M{"client_key": uuid.New(), "doctor_id": c.next.id, "reason": "Người bệnh muốn đổi"}).
		want(201).is("request.status", "pending").get("request.id").(string)
	c.url = "/api/assignment-requests/" + id
	return c
}

func (c *doctorChange) handOver(who person) response {
	c.Helper()
	return c.put(who, c.url+"/handover", M{"handover_note": "Theo dõi huyết áp"})
}

func (c *doctorChange) decideIt(who person, body M) response {
	c.Helper()
	return c.put(who, c.url+"/decision", body)
}

func (t *treated) wantMainDoctor(who person) {
	t.Helper()
	open := t.db.Assignment.Query().Where(assignment.DoctorIDNotNil(), assignment.EndedAtIsNil(), assignment.EpisodeIDEQ(t.episode)).OnlyX(ctx)
	t.check(*open.DoctorID == who.id, "the wrong doctor is responsible")
}

func TestChangingTheMainDoctorMovesEverythingInOneStep(t *testing.T) {
	p := newApp(t).treat()
	p.set("follow_up_tolerance_days", "3")
	c := p.askForDoctor()
	booked := p.book(p.openSlot(p.doctor, 72*hours))
	planned := p.post(p.doctor, "/api/visits", p.newVisit(M{"planned_week": p.dayIn(60)})).want(201).id("visit.id")

	c.decideIt(c.desk, M{"approved": true}).want(403)
	c.decideIt(c.head, M{"approved": true}).refused("handover_required")
	c.handOver(c.head).want(403)
	c.handOver(p.doctor).want(200)
	c.decideIt(c.head, M{"approved": true}).want(200).is("request.status", "approved")

	p.wantMainDoctor(c.next)
	// The old doctor is out and the new one in, without signing in again.
	p.get(p.doctor, c.url).want(403)
	p.get(c.next, c.url).want(200).is("handover_note", "Theo dõi huyết áp")
	// The reception hears about the change but not what the handover says.
	p.get(c.desk, c.url).want(403)
	p.get(c.desk, "/api/assignment-requests").want(200).is("requests.0.has_handover", true)
	// The planned visit moves along; the booked one stays until the reception finds another time.
	p.check(p.db.Visit.GetX(ctx, planned).DoctorID == c.next.id, "the planned visit stayed behind")
	p.check(p.db.Visit.GetX(ctx, booked).DoctorID == p.doctor.id, "the booked visit moved")
	calls := p.db.CallTask.Query().Where(calltask.VisitIDEQ(booked), calltask.KindEQ(calltask.KindRebook)).CountX(ctx)
	p.check(calls == 1, "nobody phones about the booked visit")
	for _, who := range []person{p.account, c.next, p.doctor, c.desk} {
		p.check(p.hears(who, "doctor_change.approved") == 1, "somebody wasn't told")
	}
}

func TestSomebodyInvolvedDecidesOnlyWhenNobodyElseCan(t *testing.T) {
	a := newApp(t)
	p := a.treatBy(a.doctor(rbac.DoctorChangesDecide))
	c := p.askForDoctor()
	c.handOver(p.doctor).want(200)
	c.decideIt(p.doctor, M{"approved": true, "reason": "Tự duyệt"}).want(403)
	p.check(p.logged("access.denied") == 1, "the refusal wasn't logged")

	p.takeAwayPermissions(c.head)
	c.decideIt(p.doctor, M{"approved": true}).want(422)
	c.decideIt(p.doctor, M{"approved": true, "reason": "Chỉ có một người đủ quyền"}).want(200)
	p.wantMainDoctor(c.next)
	p.check(p.logged("doctor_change.decided_by_involved") == 1, "deciding their own request wasn't logged")
}

func TestARejectionKeepsTheDoctorAndADeciderWritesForOneWhoLeft(t *testing.T) {
	p := newApp(t).treat()
	c := p.askForDoctor()
	p.get(c.head, c.url).want(200).is("has_from_left", false)
	p.db.Account.UpdateOneID(p.doctor.id).SetStatus("suspended").ExecX(ctx)
	p.get(c.head, c.url).want(200).is("has_from_left", true)
	c.handOver(c.head).want(200)
	c.decideIt(c.head, M{"approved": false}).want(422)
	c.decideIt(c.head, M{"approved": false, "reason": "Đang giữa liệu trình"}).want(200).is("request.decision_reason", "Đang giữa liệu trình")
	p.wantMainDoctor(p.doctor)
	p.check(p.hears(c.desk, "doctor_change.rejected") == 1, "the reception wasn't told")
	c.decideIt(c.head, M{"approved": true}).refused("wrong_state")
}

func TestAFullDoctorTakesNobodyAndProposalsFollowThePatient(t *testing.T) {
	p := newApp(t).treat()
	full := p.app.doctor()
	p.db.Doctor.Update().Where(doctor.AccountIDEQ(full.id)).SetMaxPatients(0).ExecX(ctx)
	p.post(p.person(deskMay...), p.path("/doctor-change-requests"), M{"client_key": uuid.New(), "doctor_id": full.id, "reason": "Đổi"}).
		refused("doctor_full")
	c := p.askForDoctor()
	sent := p.sendRoadmapChange()
	c.handOver(p.doctor).want(200)
	c.decideIt(c.head, M{"approved": true}).want(200)
	p.get(c.next, "/api/proposals?status=pending").want(200).is("proposals.0.id", sent)
	p.get(p.doctor, "/api/proposals").want(200).has("proposals", 0)
}

// Every change joins the transaction of its log entry, so without the entry nothing changes.
func TestAChangeWhoseLogEntryFailsIsUndone(t *testing.T) {
	p := newApp(t).treat()
	p.set("follow_up_tolerance_days", "3")
	sent := p.sendRoadmapChange()
	c := p.askForDoctor()
	c.handOver(p.doctor).want(200)
	booked := p.book(p.openSlot(p.doctor, 72*hours))
	p.breakLog()

	c.decideIt(c.head, M{"approved": true}).want(500)
	p.put(p.doctor, "/api/proposals/"+sent+"/decision", M{"accepted": true}).want(500)
	p.put(p.doctor, "/api/visits/"+booked.String()+"/cancellation", M{"reason": "busy"}).want(500)
	p.post(p.doctor, p.path("/therapy-orders"), newOrder("assessment")).want(500)
	p.wantMainDoctor(p.doctor)
	p.check(p.db.Proposal.Query().OnlyX(ctx).Status == "pending", "the proposal was decided")
	p.check(p.db.RoadmapVersion.Query().CountX(ctx) == 1, "a draft was left behind")
	p.check(p.db.Visit.GetX(ctx, booked).Status == visit.StatusBooked, "the visit was cancelled")
	p.check(p.db.TherapyOrder.Query().Where(therapyorder.KindEQ("assessment")).CountX(ctx) == 0, "an order was left behind")
}
