package api_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/features/uploads"
)

func atTheDesk(t *testing.T) (*treated, person) {
	p := deciding(t)
	p.clinic.Files = uploads.Files{}
	return p, p.person(registrarMay...)
}

func (t *treated) represented(desk person, change M) M {
	t.Helper()
	body := M{
		"client_key": uuid.New(), "kind": "family_chosen", "paper_kind": "family_letter", "full_name": "Trần Bình",
		"date_of_birth": "1985-05-20", "relationship": "Con", "is_fully_capable": true, "has_confirmed": true,
		"paper_file_id":    t.attach(desk, "/api/representative-paper-files", "%PDF-1.7 letter").want(201).id("file_id"),
		"identity_file_id": t.attach(desk, "/api/identity-paper-files", "%PDF-1.7 identity").want(201).id("file_id"),
	}
	for key, value := range change {
		body[key] = value
	}
	return body
}

func (t *treated) active() int {
	return t.db.Representative.Query().Where(representative.PatientIDEQ(t.patient.ID), representative.EndedAtIsNil()).CountX(ctx)
}

func TestARepresentativeNeedsTheRightPapers(t *testing.T) {
	p, desk := atTheDesk(t)
	path := p.about("/representatives")
	p.post(p.doctor, path, p.represented(desk, nil)).want(403)
	p.post(desk, path, p.represented(desk, nil)).refused("patient_decides")
	p.assess(p.doctor, false).want(201)

	young := p.clinic.Today().AddDate(-18, 0, 1).Format(time.DateOnly)
	for _, wrong := range []M{
		{"paper_kind": "patient_letter"}, {"kind": "legal", "paper_kind": "birth_certificate"}, {"kind": "patient_chosen"},
		{"kind": "organization", "paper_kind": "organization_letter"}, {"relationship": " "}, {"date_of_birth": young},
		{"is_fully_capable": false}, {"has_confirmed": false}, {"paper_file_id": uuid.New()}, {"identity_file_id": uuid.New()},
		{"account_email": "nobody@example.test"}, {"account_email": p.db.Account.GetX(ctx, p.account.id).Email},
	} {
		p.post(desk, path, p.represented(desk, wrong)).want(422)
	}
	p.check(p.active() == 0, "somebody was stored without papers")

	first := p.post(desk, path, p.represented(desk, nil)).want(201).is("representative.has_papers", true).id("representative.id")
	p.check(p.openCalls(calltask.KindFindRepresentative) == 0, "a representative is still looked for")
	p.get(desk, p.about("")).want(200).is("patient.decision_maker.name", "Trần Bình").
		is("patient.decision_maker.may_consent_to_data", false)

	p.post(desk, path, p.represented(desk, M{"replaces_id": first, "paper_kind": "court_decision"})).want(422)
	p.post(desk, path, p.represented(desk, nil)).refused("representative_changed")
	p.check(p.db.Representative.GetX(ctx, first).EndedAt == nil, "the first one lost their role")
}

func TestRepresentativesChangeInOneStep(t *testing.T) {
	p, desk := atTheDesk(t)
	p.assess(p.doctor, false).want(201)
	path := p.about("/representatives")
	body := p.represented(desk, nil)
	first := p.post(desk, path, body).want(201).id("representative.id")
	p.post(desk, path, body).want(201).is("representative.id", first)

	guardian := M{"replaces_id": first, "kind": "legal", "paper_kind": "guardianship_decision", "full_name": "Trần Chi"}
	changes := []M{p.represented(desk, guardian), p.represented(desk, guardian)}
	codes := make([]int, len(changes))
	var both sync.WaitGroup
	for i, change := range changes {
		both.Go(func() { codes[i] = p.send("POST", path, desk.token, change).Code })
	}
	both.Wait()
	p.check(codes[0]+codes[1] == 201+409, "both changes, or neither, went through")
	p.check(p.active() == 1, "there isn't exactly one representative")
	p.check(p.logged("representative.assigned") == 2 && p.logged("representative.ended") == 1, "the change wasn't logged once")
	p.check(p.hears(p.doctor, "representative.changed") == 2, "the main doctor wasn't told")
	p.get(desk, p.about("")).want(200).is("patient.decision_maker.may_consent_to_data", true)
	p.get(p.doctor, path).want(200).has("representatives", 2).is("representatives.1.end_reason", "replaced")
}

func TestStoppingARepresentative(t *testing.T) {
	p, desk := atTheDesk(t)
	p.assess(p.doctor, false).want(201)
	id := p.post(desk, p.about("/representatives"), p.represented(desk, nil)).want(201).id("representative.id")
	stop, why := "/api/representatives/"+id.String()+"/ending", M{"reason": "Không liên lạc được"}
	p.put(p.doctor, stop, why).want(403)
	p.put(desk, stop, why).want(200).is("representative.end_reason", "stopped")
	p.check(p.openCalls(calltask.KindFindRepresentative) == 1, "nobody looks for another one")
	p.get(desk, p.about("")).want(200).is("patient.decision_maker.kind", "clinic")
}

func TestOnlyTheReceptionSeesTheIdentityPaper(t *testing.T) {
	p, desk := atTheDesk(t)
	p.assess(p.doctor, false).want(201)
	id := p.post(desk, p.about("/representatives"), p.represented(desk, nil)).want(201).id("representative.id")
	path := "/api/representatives/" + id.String()
	shown := p.get(desk, path+"/identity").want(200)
	p.check(shown.Body.String() == "%PDF-1.7 identity", "another file")
	p.check(shown.Header().Get("Cache-Control") == "private, no-store", "the photo may be cached")
	p.get(desk, path+"/paper").want(200)
	p.get(p.doctor, path+"/identity").want(403)
	p.attach(p.doctor, "/api/identity-paper-files", "%PDF-1.7").want(403)
}

func TestAChildMayComeAlone(t *testing.T) {
	p, desk := atTheDesk(t)
	born := p.clinic.Today().AddDate(-10, 0, 0).Format(time.DateOnly)
	child := func(change M) response {
		body := newPatient(M{"date_of_birth": born, "phone": nil})
		for key, value := range change {
			body[key] = value
		}
		return p.post(desk, "/api/patients", body)
	}
	child(nil).want(201).is("patient.decision_maker.kind", "clinic")
	child(M{"contact_name": "Lê Chi"}).want(201).is("patient.decision_maker.kind", "temporary_signer")
	volunteer := M{"contact_name": "Lê Chi", "contact_kind": "volunteer"}
	id := child(volunteer).want(201).is("patient.decision_maker.kind", "clinic").id("patient.id")
	child(M{"uses_app": true}).want(422)
	isLooked := calltask.And(calltask.PatientIDEQ(id), calltask.KindEQ(calltask.KindFindRepresentative))
	p.check(p.db.CallTask.Query().Where(isLooked).CountX(ctx) == 1, "nobody looks for the parents")

	path := "/api/patients/" + id.String() + "/representatives"
	p.post(desk, path, p.represented(desk, nil)).want(422)
	p.post(desk, path, p.represented(desk, M{"kind": "legal", "paper_kind": "power_of_attorney"})).want(422)
	p.post(desk, path, p.represented(desk, M{"kind": "legal", "paper_kind": "birth_certificate"})).want(201)
	p.get(desk, "/api/patients/"+id.String()).want(200).is("patient.decision_maker.may_consent_to_data", true)
}

func TestRemovingANameIsNoAssessment(t *testing.T) {
	p, desk := atTheDesk(t)
	body := newPatient(M{"contact_name": "Lê Chi"})
	id := p.post(desk, "/api/patients", body).want(201).is("patient.decision_maker.is_capacity_pending", true).id("patient.id")
	delete(body, "client_key")
	delete(body, "contact_name")
	path := "/api/patients/" + id.String()
	p.put(desk, path, body).want(200).is("patient.decision_maker.kind", "nobody").is("patient.decision_maker.is_capacity_pending", true)

	p.db.Patient.UpdateOneID(id).ClearCapacityFlaggedAt().SetAppAgreedAt(p.clinic.Now()).ExecX(ctx)
	body["contact_name"], body["uses_app"] = "Lê Chi", true
	p.put(desk, path, body).want(200).is("patient.decision_maker.kind", "temporary_signer").is("patient.uses_app", true)
	stored := p.db.Patient.Query().Where(patient.IDEQ(id)).OnlyX(ctx)
	p.check(stored.CapacityFlaggedAt != nil, "a relative who signs didn't raise the question")
}
