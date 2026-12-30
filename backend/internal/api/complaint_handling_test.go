package api_test

import (
	"testing"

	"preludehealth/backend/internal/platform/rbac"
)

func TestAHandlerSeesWhoMayAnswerAndWhoItIsAbout(t *testing.T) {
	d := newComplaintsDesk(t)
	p := d.treat()
	p.patient.Update().SetPhone("0900000222").SetDateOfBirth(d.clinic.Today().AddDate(-50, 0, 0)).ExecX(ctx)
	d.named(d.head, "Khánh")
	d.named(p.doctor, "Lan")
	id := d.sent(p.account, "clinical", false)

	shown := d.get(d.head, complaintPath(id, "")).want(200).
		is("complaint.details.patient.id", p.patient.ID).
		is("complaint.details.sender_phone", "0900000222").
		is("complaint.details.handling.is_patient_sender", true).
		is("complaint.details.handling.main_doctor", "Lan Phạm").
		is("complaint.details.handling.answerers.0.name", "Khánh Phạm").
		is("complaint.details.handling.answerers.0.is_system_account", false).
		is("complaint.details.handling.can_open_record", false).
		is("complaint.details.handling.recorded_by", nil).
		has("complaint.details.handling.answerers", 1)
	d.check(shown.get("complaint.details.patient.date_of_birth") != nil, "no date of birth")

	d.allow(d.head, rbac.PatientsView)
	d.get(d.head, complaintPath(id, "")).want(200).is("complaint.details.handling.can_open_record", true)

	d.put(d.head, complaintPath(id, "/answer"), answered("Đã xem lại", "app")).want(204)
	d.get(d.head, complaintPath(id, "")).want(200).has("complaint.details.handling.answerers", 0)
}

func TestARecordedComplaintNamesWhoWroteItDownAndGuessesNoPatient(t *testing.T) {
	d := newComplaintsDesk(t)
	d.named(d.reception, "Mai")
	d.named(d.admin, "Quỳnh")
	id := d.recorded("administrative", false)

	d.get(d.admin, complaintPath(id, "")).want(200).
		is("complaint.details.sender_phone", complaintPhone).
		is("complaint.details.handling.recorded_by", "Mai Phạm").
		is("complaint.details.handling.main_doctor", nil).
		is("complaint.details.handling.answerers.0.name", "Quỳnh Phạm").
		is("complaint.details.handling.can_open_record", false).
		is("complaint.details.patient", nil)
}

func TestTheSenderAndTheReducedViewGetNothingAboutTheHandling(t *testing.T) {
	d := newComplaintsDesk(t)
	p := d.treat()
	id := d.sent(p.account, "clinical", false)

	d.get(d.reception, complaintPath(id, "")).want(200).hidden("handling", "answerers", "main_doctor")

	d.allow(p.account, rbac.ComplaintsReceive)
	d.get(p.account, complaintPath(id, "")).want(200).is("complaint.details.handling", nil)
}

func TestATitleNamesThePermissionThatAllowedTheAnswer(t *testing.T) {
	d := newComplaintsDesk(t)
	d.allow(d.head, rbac.ComplaintsManage)
	p := d.treat()

	for category, title := range map[string]string{"clinical": "head", "administrative": "admin"} {
		id := d.sent(p.account, category, false)
		d.put(d.head, complaintPath(id, "/answer"), answered("Đã xem lại", "app")).want(204)
		d.get(p.account, "/api/me/complaints").want(200).is("complaints.0.details.answered_by_title", title)
	}
}
