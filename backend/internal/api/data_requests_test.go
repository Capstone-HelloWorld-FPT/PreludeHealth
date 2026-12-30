package api_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/rbac"
)

const dataRequestDetails = "Nội dung yêu cầu mẫu"

type dataDesk struct {
	*app
	reception, admin, head person
}

func newDataDesk(t *testing.T, change ...func(*config.Config)) *dataDesk {
	t.Helper()
	a := newApp(t, change...)
	a.clinic.DecisionMakers = patients.DecisionMakers{Clock: a.clinic.Clock}
	return &dataDesk{
		app:       a,
		reception: a.person(rbac.DataRequestsReceive),
		admin:     a.person(rbac.DataRequestsManage),
		head:      a.person(rbac.DataRequestsClinicalAnswer),
	}
}

func (d *dataDesk) deciding() *treated {
	p := d.treat()
	p.patient = p.patient.Update().ClearContactName().SetDateOfBirth(d.clinic.Today().AddDate(-40, 0, 0)).SaveX(ctx)
	return p
}

func (t *treated) represents(kind representative.Kind, paper representative.PaperKind) person {
	who := t.person()
	t.db.Representative.Create().SetPatientID(t.patient.ID).SetAccountID(who.id).SetFullName("Trần Bình").SetKind(kind).
		SetPaperKind(paper).SetCreatedAt(t.clinic.Now()).ExecX(ctx)
	return who
}

func (t *treated) assessedAsUnable() {
	t.db.CapacityAssessment.Create().SetPatientID(t.patient.ID).SetCanDecide(false).SetReason("Rối loạn ý thức").
		SetAssessedBy(t.doctor.id).SetAssessedAt(t.clinic.Now()).ExecX(ctx)
}

func (t *treated) asks(kind, about string) M {
	return M{
		"client_key": uuid.New(), "subject": "patient", "patient_id": t.patient.ID, "kind": kind, "about": about,
		"details": dataRequestDetails,
	}
}

func asksAboutAccount(kind, about string) M {
	return M{"client_key": uuid.New(), "subject": "account", "kind": kind, "about": about, "details": dataRequestDetails}
}

func (d *dataDesk) atReception(body M) M {
	body["requester_kind"], body["received_on"], body["is_identity_checked"] = "patient", d.dayIn(0), true
	return body
}

func (d *dataDesk) sent(who person, body M) uuid.UUID {
	d.Helper()
	return d.post(who, "/api/me/data-requests", body).want(201).id("data_request.id")
}

func dataRequestPath(id uuid.UUID, rest string) string {
	return "/api/data-requests/" + id.String() + rest
}

func (r response) quotesNothing(more ...string) response {
	r.t.Helper()
	for _, secret := range append(more, dataRequestDetails, "details", "content", "requester") {
		if strings.Contains(r.Body.String(), secret) {
			r.t.Fatalf("shows %q: %s", secret, r.Body)
		}
	}
	return r
}

func TestOnlyThePatientOrTheirRepresentativeByLawAsksAboutTheirData(t *testing.T) {
	d := newDataDesk(t)
	mayAsk := func(who person, p *treated) {
		t.Helper()
		d.post(who, "/api/me/data-requests", p.asks("access", "clinical")).want(201)
		d.get(who, "/api/me/data-requests/options").want(200).has("patients", 1)
	}
	mayOnlyAskAboutOwnAccount := func(who person, p *treated) {
		t.Helper()
		d.post(who, "/api/me/data-requests", p.asks("access", "clinical")).refused("not_entitled")
		d.get(who, "/api/me/data-requests/options").want(200).has("patients", 0)
		d.sent(who, asksAboutAccount("access", "account"))
	}

	adult := d.deciding()
	mayAsk(adult.account, adult)

	flagged := d.deciding()
	flagged.patient.Update().SetCapacityFlaggedAt(d.clinic.Now()).ExecX(ctx)
	mayAsk(flagged.account, flagged)
	unassessed := d.treat()
	mayAsk(unassessed.account, unassessed)

	child := d.deciding()
	child.patient.Update().SetDateOfBirth(d.clinic.Today().AddDate(-17, 0, 0)).ExecX(ctx)
	mayOnlyAskAboutOwnAccount(child.account, child)
	mayAsk(child.represents(representative.KindLegal, representative.PaperKindBirthCertificate), child)

	unable := d.deciding()
	unable.assessedAsUnable()
	mayOnlyAskAboutOwnAccount(unable.account, unable)

	underCourt := d.deciding()
	guardian := underCourt.represents(representative.KindLegal, representative.PaperKindCourtDecision)
	mayOnlyAskAboutOwnAccount(underCourt.account, underCourt)
	mayAsk(guardian, underCourt)

	for _, chosen := range []struct {
		kind  representative.Kind
		paper representative.PaperKind
	}{
		{representative.KindLegal, representative.PaperKindPowerOfAttorney},
		{representative.KindPatientChosen, representative.PaperKindPatientLetter},
		{representative.KindFamilyChosen, representative.PaperKindFamilyLetter},
		{representative.KindOrganization, representative.PaperKindOrganizationLetter},
	} {
		p := d.deciding()
		p.assessedAsUnable()
		mayOnlyAskAboutOwnAccount(p.represents(chosen.kind, chosen.paper), p)
	}
}

func TestACaregiverMayNotAskAboutThePatient(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	caregiver := d.person()
	d.fakes.CaregiverGroups = map[care.Group][]int64{care.ScheduleGroup: {caregiver.id}}

	d.post(caregiver, "/api/me/data-requests", p.asks("access", "clinical")).refused("not_entitled")
	d.check(d.logged("access.denied") == 1, "the attempt wasn't logged")
	unknown := p.asks("access", "clinical")
	unknown["patient_id"] = uuid.New()
	d.post(caregiver, "/api/me/data-requests", unknown).refused("not_entitled")
	d.sent(caregiver, asksAboutAccount("erase", "files"))
	d.check(d.db.DataRequest.Query().CountX(ctx) == 1, "something else was stored")
}

func TestTheDeskChecksPapersAndNobodyTakesInTheirOwnRequest(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()

	unchecked := d.atReception(p.asks("correct", "administrative"))
	unchecked["is_identity_checked"] = false
	d.post(d.reception, "/api/data-requests", unchecked).want(422)
	late := d.atReception(p.asks("correct", "administrative"))
	late["received_on"] = d.dayIn(1)
	d.post(d.reception, "/api/data-requests", late).want(422)
	d.post(p.account, "/api/data-requests", d.atReception(p.asks("correct", "administrative"))).want(403)

	d.allow(p.account, rbac.DataRequestsReceive)
	d.post(p.account, "/api/data-requests", d.atReception(p.asks("correct", "administrative"))).want(403)
	guardian := p.represents(representative.KindLegal, representative.PaperKindGuardianshipDecision)
	d.allow(guardian, rbac.DataRequestsReceive)
	own := d.atReception(p.asks("access", "administrative"))
	own["requester_kind"] = "representative"
	own["representative_id"] = d.db.Representative.Query().OnlyIDX(ctx)
	d.post(guardian, "/api/data-requests", own).want(403)
	d.check(d.db.DataRequest.Query().CountX(ctx) == 0, "a refused request was stored")

	d.post(d.reception, "/api/data-requests", own).want(201).is("data_request.channel", "counter").
		is("data_request.details.requester_kind", "representative").is("data_request.details.requester_name", "Trần Bình")
	d.get(guardian, "/api/me/data-requests").want(200).has("data_requests", 1)
}

func TestTheDeskAsksForAnAccountThatCanNoLongerSignIn(t *testing.T) {
	d := newDataDesk(t)
	owner := d.person()
	email := d.db.Account.GetX(ctx, owner.id).Email
	body := asksAboutAccount("erase", "files")
	body["requester_kind"], body["received_on"], body["is_identity_checked"] = "account_owner", d.dayIn(0), true
	body["account_email"] = email
	d.post(d.reception, "/api/data-requests", body).want(422)

	d.db.Account.UpdateOneID(owner.id).SetStatus(account.StatusSuspended).ExecX(ctx)
	d.post(d.reception, "/api/data-requests", body).want(201).is("data_request.handler", "admin").
		is("data_request.details.account.id", owner.id).is("data_request.details.can_tell_in_app", false)
}

func TestARequestGetsItsDaysAndIsStoredOnce(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	body := p.asks("erase", "files")
	first := d.post(p.account, "/api/me/data-requests", body).want(201).is("data_request.status", "received").
		is("data_request.ack_due_on", d.dayIn(2)).is("data_request.due_on", d.dayIn(20)).
		is("data_request.handler", "admin").is("data_request.details.content", dataRequestDetails)
	again := d.post(p.account, "/api/me/data-requests", body).want(201)
	d.check(again.id("data_request.id") == first.id("data_request.id"), "sending it again stored another")

	d.check(d.db.DataRequest.Query().CountX(ctx) == 1 && d.logged("data_request.received") == 1, "not stored and logged once")
	d.check(d.hears(p.account, "data_request.received") == 1, "the requester wasn't told once that it arrived")
	d.check(d.hears(d.admin, "data_request.assigned") == 1, "whoever handles it wasn't told once")
	d.check(d.hears(d.reception, "data_request.assigned") == 0, "the reception was told of files")
	for _, notice := range d.db.Notification.Query().AllX(ctx) {
		d.check(!strings.Contains(notice.Title+notice.Body, dataRequestDetails), "a notice quotes the request")
	}

	d.post(p.account, "/api/me/data-requests", asksAboutAccount("erase", "clinical")).want(422)
	d.post(p.account, "/api/me/data-requests", p.asks("access", "account")).want(422)
	empty := p.asks("access", "clinical")
	empty["details"] = "  "
	d.post(p.account, "/api/me/data-requests", empty).want(422)
}

func TestARequestNeedsNoAgreementToTheApplication(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	d.fakes.AppUsers = nil
	d.sent(p.account, p.asks("object", "administrative"))
}

func TestTheReceptionAndTheAdministratorNeverReadAClinicalRequest(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	name, patientID := "An Trần", p.patient.ID.String()
	body := d.atReception(p.asks("correct", "clinical"))

	for range 2 {
		id := d.post(d.reception, "/api/data-requests", body).want(201).quotesNothing(name, patientID).
			is("data_request.about", "clinical").is("data_request.handler", "main_doctor").id("data_request.id")
		d.get(d.reception, dataRequestPath(id, "")).want(200).quotesNothing(name, patientID)
		d.get(d.admin, dataRequestPath(id, "")).want(200).quotesNothing(name, patientID)
	}
	d.get(d.reception, "/api/data-requests").want(200).has("data_requests", 1).quotesNothing(name, patientID)
	d.get(d.admin, "/api/data-requests").want(200).has("data_requests", 1).quotesNothing(name, patientID)
	d.get(d.reception, "/api/me/data-requests").want(200).has("data_requests", 0)
	d.check(d.logged("record.viewed") == 0, "a reduced view was logged as a full one")

	id := d.db.DataRequest.Query().OnlyIDX(ctx)
	d.get(p.doctor, dataRequestPath(id, "")).want(200).is("data_request.details.content", dataRequestDetails)
	d.get(d.head, dataRequestPath(id, "")).want(200).is("data_request.details.patient.id", patientID)
	d.get(p.doctor, "/api/data-requests").want(200).has("data_requests", 1)
	d.check(d.logged("record.viewed") == 2, "the full views weren't logged")

	other := d.doctor()
	d.get(other, "/api/data-requests").want(200).has("data_requests", 0)
	d.get(other, dataRequestPath(id, "")).want(403)
	d.get(p.account, dataRequestPath(id, "")).want(403)
	d.check(d.hears(p.doctor, "data_request.assigned") == 1, "the main doctor wasn't told once")
	d.check(d.hears(d.head, "data_request.assigned") == 0, "the Trưởng khoa was told of a patient with a doctor")
}

func TestStaffNeverReadARequestAboutTheirOwnDataThroughTheirRights(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	guardian := p.represents(representative.KindLegal, representative.PaperKindCourtDecision)
	id := d.sent(guardian, p.asks("access", "administrative"))
	d.allow(p.account, rbac.DataRequestsManage)

	d.get(p.account, dataRequestPath(id, "")).want(403)
	d.get(p.account, "/api/data-requests").want(200).has("data_requests", 0)
	d.check(d.hears(p.account, "data_request.assigned") == 0, "told to follow a request about themselves")

	_, token := d.signUp(superAdmin)
	d.get(person{token: token}, dataRequestPath(id, "")).want(200).is("data_request.details.content", dataRequestDetails)
	d.check(d.logged("record.viewed") == 1, "the view of a super admin wasn't logged")
}
