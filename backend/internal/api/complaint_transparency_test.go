package api_test

import (
	"testing"

	"preludehealth/backend/internal/platform/rbac"
)

func (d *complaintsDesk) named(who person, firstName string) {
	d.db.Account.UpdateOneID(who.id).SetFirstName(firstName).SetLastName("Phạm").ExecX(ctx)
}

func TestASenderSeesWhoAnswersAndWhoActed(t *testing.T) {
	d := newComplaintsDesk(t)
	sender := d.person()
	id := d.sent(sender, "clinical", false)
	d.named(d.head, "Khánh")

	d.get(sender, "/api/me/complaints").want(200).
		is("answer_working_days", 7).
		is("complaints.0.details.answering_role", "head").
		is("complaints.0.details.acknowledged_via", "app").
		is("complaints.0.details.acknowledged_by", nil).
		is("complaints.0.details.answered_by", nil).
		is("complaints.0.details.rerouted_at", nil).
		is("complaints.0.details.extended_at", nil)
	d.check(!d.complaint(id).CreatedAt.IsZero(), "no sending time")

	d.put(d.head, complaintPath(id, "/extension"), M{
		"reason": "Cần xem lại hồ sơ", "new_due_on": d.dayIn(10), "told_via": "app",
	}).want(204)
	d.put(d.head, complaintPath(id, "/answer"), answered("Đã xem lại", "app")).want(204)

	shown := d.get(sender, "/api/me/complaints").want(200).
		is("complaints.0.details.answered_by", "Khánh Phạm")
	d.check(shown.get("complaints.0.details.extended_at") != nil, "no time for the new date")
	d.check(shown.get("complaints.0.details.sent_at") != nil, "no time for the sending")
}

func TestEveryKindOfComplaintNamesItsAnsweringRole(t *testing.T) {
	d := newComplaintsDesk(t)
	sender := d.person()
	d.named(d.admin, "Quỳnh")

	d.sent(sender, "administrative", false)
	d.get(sender, "/api/me/complaints").want(200).is("complaints.0.details.answering_role", "admin")

	aboutHead := d.sent(sender, "clinical", true)
	d.get(sender, "/api/me/complaints").want(200).is("complaints.0.details.answering_role", "second_approver")

	d.takeAwayPermissions(d.second)
	d.get(sender, "/api/me/complaints").want(200).is("complaints.0.details.answering_role", "nobody")

	d.put(d.admin, complaintPath(aboutHead, "/answer"), M{"told_via": "paper"}).want(204)
	d.allow(d.second, rbac.ComplaintsHeadAnswer)
	d.get(sender, "/api/me/complaints").want(200).
		is("complaints.0.details.answering_role", "nobody").
		is("complaints.0.details.answered_by", "Quỳnh Phạm")
}

func TestASenderReadsWhyTheirComplaintWasPassedOn(t *testing.T) {
	d := newComplaintsDesk(t)
	sender := d.person()
	id := d.sent(sender, "clinical", false)
	d.named(d.head, "Khánh")

	d.put(d.head, complaintPath(id, "/routing"), routed("administrative", false)).want(204)

	d.get(sender, "/api/me/complaints").want(200).
		is("complaints.0.details.answering_role", "admin").
		is("complaints.0.details.reroute_reason", "Ghi nhầm loại việc").
		is("complaints.0.details.rerouted_by", "Khánh Phạm")
}

func TestAReasonWrittenOnlyForStaffStaysWithStaff(t *testing.T) {
	d := newComplaintsDesk(t)
	sender := d.person()
	id := d.sent(sender, "clinical", false)
	d.put(d.head, complaintPath(id, "/routing"), routed("administrative", false)).want(204)
	d.db.Complaint.UpdateOneID(id).SetIsRerouteReasonShared(false).ExecX(ctx)

	mine := d.get(sender, "/api/me/complaints").want(200).
		is("complaints.0.details.reroute_reason", nil)
	d.check(mine.get("complaints.0.details.rerouted_at") != nil, "the sender doesn't learn that it was passed on")

	d.get(d.admin, complaintPath(id, "")).want(200).is("complaint.details.reroute_reason", "Ghi nhầm loại việc")
}
