package api_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

type complaintsDesk struct {
	*app
	reception, admin, head, second person
}

func newComplaintsDesk(t *testing.T) *complaintsDesk {
	t.Helper()
	a := newApp(t)
	return &complaintsDesk{
		app:       a,
		reception: a.person(rbac.ComplaintsReceive),
		admin:     a.person(rbac.ComplaintsManage),
		head:      a.person(rbac.ComplaintsClinicalAnswer),
		second:    a.person(rbac.ComplaintsHeadAnswer),
	}
}

const (
	complaintSender  = "Trần Văn Bình"
	complaintPhone   = "0900000111"
	complaintContent = "Nội dung khiếu nại mẫu"
)

func (a *app) atCounter(category string, isAboutHead bool) M {
	return M{
		"client_key": uuid.New(), "channel": "counter", "category": category, "is_about_head": isAboutHead,
		"sender_name": complaintSender, "sender_phone": complaintPhone, "content": complaintContent,
		"received_on": a.dayIn(0), "is_acknowledged": false, "wanted_via": "paper",
	}
}

func inApp(category string, isAboutHead bool) M {
	return M{
		"client_key": uuid.New(), "category": category, "is_about_head": isAboutHead, "content": complaintContent,
		"wanted_via": "app",
	}
}

func (d *complaintsDesk) recorded(category string, isAboutHead bool) uuid.UUID {
	d.Helper()
	return d.post(d.reception, "/api/complaints", d.atCounter(category, isAboutHead)).want(201).id("complaint.id")
}

func (d *complaintsDesk) sent(who person, category string, isAboutHead bool) uuid.UUID {
	d.Helper()
	return d.post(who, "/api/me/complaints", inApp(category, isAboutHead)).want(201).id("complaint.id")
}

func complaintPath(id uuid.UUID, rest string) string { return "/api/complaints/" + id.String() + rest }

func (r response) hidden(more ...string) response {
	r.t.Helper()
	for _, secret := range append(more, complaintSender, complaintPhone, complaintContent, "details", "is_about_head") {
		if strings.Contains(r.Body.String(), secret) {
			r.t.Fatalf("shows %q: %s", secret, r.Body)
		}
	}
	return r
}

func TestAComplaintComesInThroughThreeChannelsAndOnlyOnce(t *testing.T) {
	d := newComplaintsDesk(t)
	patient := d.person()

	fromApp := inApp("clinical", false)
	first := d.post(patient, "/api/me/complaints", fromApp).want(201).
		is("complaint.channel", "app").is("complaint.status", "acknowledged").is("complaint.details.content", complaintContent).
		is("complaint.ack_due_on", d.dayIn(3)).is("complaint.answer_due_on", d.dayIn(7))
	again := d.post(patient, "/api/me/complaints", fromApp).want(201)
	d.check(again.id("complaint.id") == first.id("complaint.id"), "sending it again stored another")
	sent := d.db.Complaint.Query().OnlyX(ctx)
	d.check(sent.CreatedAt.Equal(*sent.AcknowledgedAt), "it was acknowledged at another moment than it was sent")

	counter := d.atCounter("administrative", false)
	atCounter := d.post(d.reception, "/api/complaints", counter).want(201).is("complaint.status", "received")
	again = d.post(d.reception, "/api/complaints", counter).want(201)
	d.check(again.id("complaint.id") == atCounter.id("complaint.id"), "recording it again stored another")

	phoned := d.atCounter("administrative", false)
	phoned["channel"], phoned["is_acknowledged"] = "phone", true
	d.post(d.reception, "/api/complaints", phoned).want(201).
		is("complaint.status", "acknowledged").is("complaint.details.acknowledged_via", "phone")

	d.check(d.db.Complaint.Query().CountX(ctx) == 3, "not three complaints")
	d.check(d.logged("complaint.received") == 3, "not one log entry for each")
	d.check(d.hears(patient, "complaint.received") == 1, "the sender wasn't told once that it arrived")
	d.check(d.hears(d.head, "complaint.assigned") == 1, "the Trưởng khoa wasn't told of the clinical one")
	d.check(d.hears(d.admin, "complaint.assigned") == 3, "whoever follows complaints wasn't told of each")
	d.get(patient, "/api/me/complaints").want(200).has("complaints", 1).is("calendar", "none")

	late := d.atCounter("clinical", false)
	late["received_on"] = d.dayIn(1)
	d.post(d.reception, "/api/complaints", late).want(422)
	empty := d.atCounter("clinical", false)
	empty["content"] = "   "
	d.post(d.reception, "/api/complaints", empty).want(422)
	d.post(patient, "/api/complaints", d.atCounter("clinical", false)).want(403)
}

func TestTheReceptionNeverGetsAClinicalComplaintBack(t *testing.T) {
	d := newComplaintsDesk(t)
	patient := d.db.Patient.Create().SetFirstName("Hòa").SetLastName("Lê").SetCreatedBy(d.reception.id).SaveX(ctx)
	body := d.atCounter("clinical", false)
	body["patient_id"] = patient.ID

	for range 2 {
		id := d.post(d.reception, "/api/complaints", body).want(201).hidden("Hòa", patient.ID.String()).
			is("complaint.category", "clinical").id("complaint.id")
		d.get(d.reception, complaintPath(id, "")).want(200).hidden("Hòa", patient.ID.String())
	}
	d.get(d.reception, "/api/complaints").want(200).has("complaints", 1).hidden("Hòa", patient.ID.String())

	id := d.db.Complaint.Query().OnlyIDX(ctx)
	d.get(d.head, complaintPath(id, "")).want(200).
		is("complaint.details.content", complaintContent).is("complaint.details.patient.id", patient.ID)
}

func TestWhoOnlyFollowsDeadlinesSeesNoClinicalContent(t *testing.T) {
	d := newComplaintsDesk(t)
	clinical, administrative := d.recorded("clinical", false), d.recorded("administrative", false)
	aboutHead := d.recorded("administrative", true)

	d.get(d.admin, complaintPath(clinical, "")).want(200).hidden().is("complaint.status", "received")
	d.get(d.admin, complaintPath(aboutHead, "")).want(200).hidden().is("complaint.needs_paper_answer", false)
	d.get(d.admin, complaintPath(administrative, "")).want(200).is("complaint.details.content", complaintContent)
	list := d.get(d.admin, "/api/complaints").want(200).has("complaints", 3)
	d.check(strings.Count(list.Body.String(), complaintContent) == 1, "the list quotes more than the administrative one")
	d.check(d.logged("record.viewed") == 1, "not exactly the full view was logged")
}

func TestTheHeadNeverSeesAComplaintAboutThemselves(t *testing.T) {
	d := newComplaintsDesk(t)
	d.allow(d.head, rbac.ComplaintsManage)
	d.allow(d.head, rbac.ComplaintsReceive)
	clinical, administrative := d.recorded("clinical", true), d.recorded("administrative", true)

	d.get(d.head, "/api/complaints").want(200).has("complaints", 0)
	d.get(d.head, complaintPath(clinical, "")).want(403)
	d.get(d.head, complaintPath(administrative, "")).want(403)
	d.check(d.hears(d.head, "complaint.assigned") == 0, "the Trưởng khoa was told of a complaint about them")
	d.check(d.hears(d.second, "complaint.assigned") == 2, "the second approver wasn't told")
	d.check(d.hears(d.admin, "complaint.assigned") == 2, "whoever follows complaints wasn't told")
	d.check(d.logged("access.denied") == 2, "the refusals weren't logged")
	d.get(d.second, "/api/complaints").want(200).has("complaints", 2).is("complaints.0.details.is_about_head", true)

	d.post(d.head, "/api/complaints", d.atCounter("clinical", true)).want(201).hidden()
}

func TestPeopleSeeOnlyTheirOwnComplaints(t *testing.T) {
	d := newComplaintsDesk(t)
	sender, other := d.person(), d.person()
	id := d.sent(sender, "clinical", false)

	d.get(other, "/api/me/complaints").want(200).has("complaints", 0)
	d.get(other, "/api/complaints").want(403)
	d.get(other, complaintPath(id, "")).want(403)
	d.get(d.second, complaintPath(id, "")).want(403)
	d.get(d.second, "/api/complaints").want(200).has("complaints", 0)

	_, token := d.signUp(superAdmin)
	root := person{token: token}
	d.get(root, complaintPath(id, "")).want(200).is("complaint.details.content", complaintContent)
	entry := d.db.AccessLog.Query().Where(accesslog.ActionEQ("record.viewed")).OnlyX(ctx)
	d.check(*entry.ActorRole == "super_admin" && *entry.EntityID == id.String(), "the view wasn't logged")
	d.get(root, "/api/complaints").want(200).has("complaints", 1)
	d.check(d.logged("record.viewed") == 2, "the list wasn't logged")
}

func TestAnOpenComplaintChangesNothingInTheTreatment(t *testing.T) {
	p := treatWithNumbers(t)
	p.post(p.account, "/api/me/complaints", inApp("clinical", false)).want(201)

	p.book(p.openSlot(p.doctor, 72*hours))
	technique := p.technique("Tập ngồi")
	p.group(care.FitSuitable, technique)
	p.inTraining(everyDay(technique))
	p.get(p.account, "/api/me/exercises").want(200).is("state", "active")
}
