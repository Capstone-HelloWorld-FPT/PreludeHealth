package api_test

import (
	"sync"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/rbac"
)

func answered(text, toldVia string) M { return M{"answer": text, "told_via": toldVia} }

func routed(category string, isAboutHead bool) M {
	return M{"category": category, "is_about_head": isAboutHead, "reason": "Ghi nhầm loại việc"}
}

func (a *app) complaint(id uuid.UUID) *ent.Complaint { return a.db.Complaint.GetX(ctx, id) }

func TestStaffNeverAnswerTheirOwnComplaintOrOneAboutThem(t *testing.T) {
	d := newComplaintsDesk(t)
	sent := d.sent(d.head, "clinical", false)
	body := d.atCounter("clinical", false)
	body["patient_id"] = d.db.Patient.Create().SetAccountID(d.head.id).SetFirstName("Khánh").SetLastName("Phạm").
		SetCreatedBy(d.reception.id).SaveX(ctx).ID
	about := d.post(d.reception, "/api/complaints", body).want(201).id("complaint.id")

	d.put(d.head, complaintPath(sent, "/answer"), answered("Tự trả lời", "app")).want(403)
	d.put(d.head, complaintPath(about, "/answer"), answered("Tự trả lời", "phone")).want(403)
	d.put(d.head, complaintPath(about, "/acknowledgement"), M{"told_via": "phone"}).want(403)
	d.get(d.head, complaintPath(about, "")).want(403)
	d.check(d.hears(d.head, "complaint.assigned") == 0, "told to handle their own complaint")
	d.check(d.logged("complaint.answered") == 0 && d.logged("access.denied") == 4, "the refusals weren't logged")
}

func TestAComplaintAboutTheHeadWantsTheSecondApprover(t *testing.T) {
	d := newComplaintsDesk(t)
	sender := d.person()
	id := d.sent(sender, "clinical", true)
	both := d.person(rbac.ComplaintsHeadAnswer, rbac.ComplaintsClinicalAnswer)
	_, token := d.signUp(superAdmin)

	d.put(both, complaintPath(id, "/answer"), answered("Trả lời", "app")).refused("needs_second_approver")
	d.put(person{token: token}, complaintPath(id, "/answer"), answered("Trả lời", "app")).refused("needs_second_approver")
	d.put(d.head, complaintPath(id, "/answer"), answered("Trả lời", "app")).want(403)
	d.put(d.admin, complaintPath(id, "/answer"), M{"told_via": "paper"}).want(403)
	d.check(d.complaint(id).Status == complaint.StatusAcknowledged, "somebody else answered it")

	d.put(d.second, complaintPath(id, "/answer"), answered("Trả lời", "app")).want(204)
	d.get(sender, "/api/me/complaints").want(200).is("complaints.0.details.answer", "Trả lời").
		is("complaints.0.status", "answered")
	d.check(d.hears(sender, "complaint.answered") == 1, "the sender wasn't told once")
}

func TestALetterAnswersWhenNobodyInTheApplicationMay(t *testing.T) {
	d := newComplaintsDesk(t)
	id := d.recorded("clinical", true)
	d.put(d.admin, complaintPath(id, "/answer"), M{"told_via": "paper"}).want(403)

	d.takeAwayPermissions(d.second)
	d.get(d.admin, complaintPath(id, "")).want(200).hidden().is("complaint.needs_paper_answer", true).
		has("complaint.actions", 2)
	d.put(d.admin, complaintPath(id, "/answer"), answered("Quản trị tự viết", "paper")).want(403)
	d.put(d.admin, complaintPath(id, "/answer"), M{"told_via": "phone"}).want(422)
	d.put(d.admin, complaintPath(id, "/acknowledgement"), M{"told_via": "paper"}).want(204)
	d.put(d.admin, complaintPath(id, "/answer"), M{"told_via": "paper"}).want(204)

	filed := d.complaint(id)
	d.check(filed.Status == complaint.StatusAnswered && filed.Answer == nil && filed.AnsweredAt != nil, "not noted")
	d.check(d.logged("complaint.answered_on_paper") == 1, "not logged once")
	d.get(d.admin, complaintPath(id, "")).want(200).is("complaint.needs_paper_answer", false).has("complaint.actions", 0)
}

func TestOnlyThoseWhoAnswerAComplaintMayMoveIt(t *testing.T) {
	d := newComplaintsDesk(t)
	id := d.recorded("clinical", false)
	d.put(d.admin, complaintPath(id, "/routing"), routed("administrative", false)).want(403)
	d.put(d.reception, complaintPath(id, "/routing"), routed("administrative", false)).want(403)
	d.put(d.head, complaintPath(id, "/routing"), M{"category": "administrative", "is_about_head": false, "reason": " "}).want(422)
	d.put(d.head, complaintPath(id, "/routing"), routed("administrative", false)).want(204)
	d.get(d.admin, complaintPath(id, "")).want(200).is("complaint.details.content", complaintContent).
		is("complaint.details.reroute_reason", "Ghi nhầm loại việc").is("complaint.answer_due_on", d.dayIn(7))
	d.check(d.logged("complaint.rerouted") == 1, "not logged once")

	aboutHead := d.recorded("administrative", true)
	d.put(d.admin, complaintPath(aboutHead, "/routing"), routed("administrative", false)).want(403)
	d.takeAwayPermissions(d.second)
	d.put(d.admin, complaintPath(aboutHead, "/routing"), routed("administrative", false)).want(403)
	d.check(d.complaint(aboutHead).IsAboutHead, "the flag was dropped")
}

func TestAnExtensionKeepsTheFirstPromise(t *testing.T) {
	d := newComplaintsDesk(t)
	sender := d.person()
	id := d.sent(sender, "clinical", false)
	until := func(days int) M {
		return M{"reason": "Cần xem lại hồ sơ", "new_due_on": d.dayIn(days), "told_via": "app"}
	}

	d.put(d.head, complaintPath(id, "/extension"), until(7)).want(422)
	d.put(d.head, complaintPath(id, "/extension"), until(10)).want(204)
	d.ahead = 24 * hours * 11
	d.put(d.head, complaintPath(id, "/extension"), until(-2)).want(422)
	d.put(d.head, complaintPath(id, "/extension"), until(5)).want(204)

	d.get(sender, "/api/me/complaints").want(200).is("complaints.0.answer_due_on", d.dayIn(-4)).
		is("complaints.0.extended_due_on", d.dayIn(5)).is("complaints.0.details.extension_reason", "Cần xem lại hồ sơ").
		is("complaints.0.is_overdue", false)
	d.check(d.hears(sender, "complaint.extended") == 2 && d.logged("complaint.extended") == 2, "not told of each")

	counter := d.recorded("clinical", false)
	d.put(d.head, complaintPath(counter, "/extension"), until(30)).want(422)
	phoned := until(30)
	phoned["told_via"] = "phone"
	d.put(d.head, complaintPath(counter, "/extension"), phoned).want(204)
	d.check(d.complaint(counter).Status == complaint.StatusAcknowledged, "telling them didn't count as acknowledging")
}

func TestASenderWhoCannotSignInIsNotToldInTheApplication(t *testing.T) {
	d := newComplaintsDesk(t)
	sender := d.person()
	id := d.sent(sender, "clinical", false)
	d.db.Account.UpdateOneID(sender.id).SetStatus(account.StatusSuspended).ExecX(ctx)

	d.get(d.head, complaintPath(id, "")).want(200).is("complaint.details.can_tell_in_app", false)
	d.put(d.head, complaintPath(id, "/answer"), answered("Trả lời", "app")).want(422)
	d.put(d.head, complaintPath(id, "/answer"), M{"told_via": "phone"}).want(422)
	d.put(d.head, complaintPath(id, "/answer"), answered("Trả lời", "phone")).want(204)
}

func TestOnlyOneOfTwoAnswersSentTogetherIsKept(t *testing.T) {
	d := newComplaintsDesk(t)
	id := d.recorded("clinical", false)
	other := d.person(rbac.ComplaintsClinicalAnswer)

	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, who := range []person{d.head, other} {
		wg.Go(func() {
			codes[i] = d.send("PUT", complaintPath(id, "/answer"), who.token, answered("Trả lời", "phone")).Code
		})
	}
	wg.Wait()

	d.check(codes[0]+codes[1] == 204+409, "not one answer and one refusal")
	d.check(d.logged("complaint.answered") == 1, "not one log entry")
	late := d.head
	if codes[0] == 204 {
		late = other
	}
	d.put(late, complaintPath(id, "/answer"), answered("Trả lời khác", "phone")).refused("already_answered")
}

func TestAnAnswerThatCannotBeLoggedChangesNothing(t *testing.T) {
	d := newComplaintsDesk(t)
	id := d.recorded("clinical", false)
	d.breakLog()

	d.put(d.head, complaintPath(id, "/answer"), answered("Trả lời", "phone")).want(500)
	filed := d.complaint(id)
	d.check(filed.Status == complaint.StatusReceived && filed.Answer == nil, "the answer was stored without its log")
}
