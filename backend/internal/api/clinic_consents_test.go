package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentconsent"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/features/uploads"
	"preludehealth/backend/internal/platform/rbac"
)

func adultWithNobodyAndAnApprovedRoadmap(t *testing.T) (*treated, person, uuid.UUID) {
	p := deciding(t)
	head := p.person(headMay...)
	p.assess(p.doctor, false).want(201)
	return p, head, p.approved(p.technique("Tập ngồi"))
}

func clinicConsentPath(version uuid.UUID) string {
	return "/api/roadmap-versions/" + version.String() + "/clinic-consent"
}

func headSays(decision string) M {
	return M{"decision": decision, "reason": "Cần tập sớm để khớp không cứng"}
}

func TestTheHeadDecidesForSomebodyWhoHasNobody(t *testing.T) {
	p, head, version := adultWithNobodyAndAnApprovedRoadmap(t)
	path, waiting := clinicConsentPath(version), "/api/waiting-clinic-consents"
	p.check(p.hears(head, "treatment_consent.clinic_decision_needed") == 1, "the head wasn't asked")
	p.get(head, waiting).want(200).has("waiting_clinic_consents", 1).
		is("waiting_clinic_consents.0.roadmap_version_id", version).
		is("waiting_clinic_consents.0.patient.id", p.patient.ID)
	p.get(p.doctor, waiting).want(403)

	p.put(head, path, M{"decision": "agreed"}).want(422)
	p.put(head, path, M{"decision": "agreed", "reason": " "}).want(422)
	p.put(p.doctor, path, headSays("agreed")).want(403)
	named := headSays("agreed")
	named["decided_by_id"] = p.doctor.id
	p.put(head, path, named).want(422)
	p.check(p.db.TreatmentConsent.Query().CountX(ctx) == 0, "a refused decision was stored")

	p.put(head, path, headSays("agreed")).want(200).
		is("treatment_consent.decided_by_kind", "clinic").is("treatment_consent.method", "in_app").
		is("treatment_consent.explained_by.id", p.doctor.id)
	consent := p.db.TreatmentConsent.Query().OnlyX(ctx)
	p.check(*consent.DeciderAccountID == head.id, "another decider than the caller was stored")
	p.get(p.doctor, p.path("/roadmap")).want(200).is("is_treatment_agreed", true)
	p.get(head, waiting).want(200).has("waiting_clinic_consents", 0)

	p.put(head, path, headSays("withdrawn")).want(200)
	p.check(p.db.TreatmentConsent.Query().CountX(ctx) == 2, "the earlier decision was changed")
	p.get(p.doctor, p.path("/roadmap")).want(200).is("is_treatment_agreed", false)
	p.get(head, waiting).want(200).has("waiting_clinic_consents", 0)
}

func TestARefusedRoadmapIsAskedAboutAgainOnceItWasRewritten(t *testing.T) {
	p := deciding(t)
	head := p.person(headMay...)
	p.assess(p.doctor, false).want(201)
	sit := p.technique("Tập ngồi")
	refused := p.approved(sit)
	p.put(head, clinicConsentPath(refused), headSays("refused")).want(200)
	p.get(head, "/api/waiting-clinic-consents").want(200).has("waiting_clinic_consents", 0)

	rewritten := p.approved(sit)
	p.check(p.hears(head, "treatment_consent.clinic_decision_needed") == 2, "the head wasn't asked about the new version")
	p.get(head, "/api/waiting-clinic-consents").want(200).has("waiting_clinic_consents", 1).
		is("waiting_clinic_consents.0.roadmap_version_id", rewritten)

	p.put(head, clinicConsentPath(rewritten), headSays("refused")).want(200).
		is("treatment_consent.roadmap_version_id", rewritten)
	p.get(head, "/api/waiting-clinic-consents").want(200).has("waiting_clinic_consents", 0)
}

func TestOnlyTheClinicReadsWhyTheHeadRefused(t *testing.T) {
	p, head, version := adultWithNobodyAndAnApprovedRoadmap(t)
	p.get(p.doctor, p.path("/roadmap")).want(200).is("clinic_refusal", nil)
	p.put(head, clinicConsentPath(version), headSays("refused")).want(200)

	reason := headSays("refused")["reason"]
	p.get(p.doctor, p.path("/roadmap")).want(200).is("clinic_refusal.decision", "refused").is("clinic_refusal.reason", reason)
	p.get(head, p.path("/roadmap")).want(200).is("clinic_refusal.reason", reason)
	p.get(p.account, p.path("/roadmap")).want(200).
		is("clinic_refusal.decision", "refused").is("clinic_refusal.reason", nil)
}

func TestNobodyDecidesAboutThemselves(t *testing.T) {
	p, head, version := adultWithNobodyAndAnApprovedRoadmap(t)
	p.patient.Update().SetAccountID(head.id).ExecX(ctx)
	p.put(head, clinicConsentPath(version), headSays("agreed")).want(403)
	p.get(head, "/api/waiting-clinic-consents").want(200).has("waiting_clinic_consents", 0)

	p.approved(p.technique("Tập đứng"))
	p.check(p.hears(head, "treatment_consent.clinic_decision_needed") == 1, "they were asked about their own roadmap")
}

func TestTheHeadIsAskedOnceWhenNobodyIsLeftToDecideAfterApproval(t *testing.T) {
	p, desk := atTheDesk(t)
	head := p.person(headMay...)
	p.approved(p.technique("Tập ngồi"))
	p.assess(p.doctor, false).want(201)
	p.check(p.hears(head, "treatment_consent.clinic_decision_needed") == 1, "the head wasn't asked")

	id := p.post(desk, p.about("/representatives"), p.represented(desk, nil)).want(201).id("representative.id")
	p.put(desk, "/api/representatives/"+id.String()+"/ending", M{"reason": "Không liên lạc được"}).want(200)
	p.check(p.hears(head, "treatment_consent.clinic_decision_needed") == 1, "asked twice about one version")
}

func TestAConsentThatStillCountsAsksNobody(t *testing.T) {
	p := deciding(t)
	head, desk := p.person(headMay...), p.person(deskMay...)
	version := p.approved(p.technique("Tập ngồi"))
	p.consent(desk, version, byCode(p, "agreed")).want(201)
	p.assess(p.doctor, false).want(201)
	p.check(p.hears(head, "treatment_consent.clinic_decision_needed") == 0, "asked although the patient had agreed")
}

func TestTheHeadOnlyDecidesWhenNobodyElseDoes(t *testing.T) {
	p := deciding(t)
	head := p.person(headMay...)
	sit := p.technique("Tập ngồi")
	draft := p.draft(sit)
	p.assess(p.doctor, false).want(201)
	p.put(head, clinicConsentPath(draft), headSays("agreed")).refused("roadmap_not_approved")

	version := p.approved(sit)
	p.assess(p.doctor, true).want(201)
	p.put(head, clinicConsentPath(version), headSays("agreed")).refused("not_needed")
	p.get(head, "/api/waiting-clinic-consents").want(200).has("waiting_clinic_consents", 0)

	p.put(p.person(registrarMay...), p.about("/capacity-flag"), M{}).want(200)
	p.put(head, clinicConsentPath(version), headSays("agreed")).refused("capacity_pending")
	p.consent(p.doctor, version, byCode(p, "agreed")).refused("capacity_pending")
}

func TestTheClinicNeverSignsAtTheCounterThoughAVolunteerCameAlong(t *testing.T) {
	p := deciding(t)
	head := p.person(headMay...)
	p.patient.Update().SetContactName("Lê Chi").SetContactKind(patient.ContactKindVolunteer).ExecX(ctx)
	p.assess(p.doctor, false).want(201)
	version := p.approved(p.technique("Tập ngồi"))
	p.consent(p.doctor, version, byCode(p, "agreed")).refused("needs_clinic_decision")
	p.check(p.db.TreatmentConsent.Query().CountX(ctx) == 0, "the clinic signed at the counter")
	p.get(head, "/api/waiting-clinic-consents").want(200).has("waiting_clinic_consents", 1)
}

func TestTheHeadKeepsTheWishesThePatientPutInWriting(t *testing.T) {
	p, head, version := adultWithNobodyAndAnApprovedRoadmap(t)
	p.clinic.Files = uploads.Files{}
	const wish = "%PDF-1.7 wish"
	p.attach(p.doctor, "/api/advance-wish-files", wish).want(403)
	body := headSays("refused")
	body["advance_wish_file_id"] = uuid.New()
	p.put(head, clinicConsentPath(version), body).want(422)

	body["advance_wish_file_id"] = p.attach(head, "/api/advance-wish-files", wish).want(201).id("file_id")
	id := p.put(head, clinicConsentPath(version), body).want(200).id("treatment_consent.id")
	shown := p.get(head, "/api/treatment-consents/"+id.String()+"/file").want(200)
	p.check(shown.Body.String() == wish, "another file")
	stored := p.db.TreatmentConsent.Query().Where(treatmentconsent.IDEQ(id)).OnlyX(ctx)
	p.check(*stored.Reason == body["reason"], "the reason wasn't stored")
}

func TestAChildWhoCameAloneEndsUpExercising(t *testing.T) {
	a := newClinicApp(t)
	a.clinic.DecisionMakers = patients.DecisionMakers{Clock: a.clinic.Clock}
	a.clinic.Consents = patients.Consents{}
	desk, doctor, head := a.person(registrarMay...), a.doctor(), a.person(headMay...)
	of := a.useExercises()
	born := a.clinic.Today().AddDate(-10, 0, 0).Format(time.DateOnly)

	id := a.post(desk, "/api/patients", newPatient(M{"date_of_birth": born, "phone": nil})).want(201).
		is("patient.decision_maker.kind", "clinic").id("patient.id")
	opening := M{"client_key": uuid.New(), "doctor_id": doctor.id, "condition_code": "I63"}
	episode := a.post(desk, "/api/patients/"+id.String()+"/episodes", opening).want(201).id("patient.episodes.0.id")
	child := &treated{app: a, doctor: doctor, patient: a.db.Patient.GetX(ctx, id), episode: episode}

	examination := child.examination(M{"findings": answers(nil), "outpatient_fitness": fitness(nil)})
	child.post(doctor, child.path("/examinations"), examination).want(201)
	atTheClinic := M{"technique_id": of["34"], "dose": "3 x 10", "is_home": false}
	version := child.post(doctor, child.path("/roadmap-drafts"), child.newDraft(atTheClinic)).want(201).id("roadmap.id")
	child.approve(version).want(200)

	therapist := a.therapist("physical")
	a.allow(therapist, rbac.TherapySessionsRecord)
	ordering := M{"client_key": uuid.New(), "kind": "therapy", "skill": "physical", "session_count": 1}
	order := child.post(doctor, child.path("/therapy-orders"), ordering).want(201).id("order.id")
	now, later := a.openSlot(therapist, 0), a.openSlot(therapist, 48*hours)
	a.put(desk, orderPath(order, "/therapist"), M{"therapist_id": therapist.id}).want(200)
	booking := M{"client_key": uuid.New(), "order_id": order, "shift_id": later.ShiftID, "starts_at": later.StartsAt}
	booked := a.post(desk, "/api/therapy-sessions", booking).want(201).id("session.id")
	broughtForwardToNow := a.db.TherapySession.UpdateOneID(booked).SetShiftID(now.ShiftID).
		SetStartsAt(now.StartsAt).SetEndsAt(now.EndsAt)
	broughtForwardToNow.ExecX(ctx)
	a.put(desk, sessionPath(booked, "/check-in"), nil).want(200)

	for key, value := range map[string]string{
		"training_systolic_min": "90", "training_systolic_max": "160", "training_diastolic_max": "100",
		"training_pulse_min": "50", "training_pulse_max": "110",
	} {
		a.set(key, value)
	}
	item := a.get(therapist, sessionPath(booked, "/work")).want(200).id("session.exercises.0.id")
	record := M{"systolic": 115, "diastolic": 75, "pulse": 80, "results": []M{{"item_id": item, "result": "done"}}}
	a.send("PUT", sessionPath(booked, "/record"), therapist.token, record).refused("not_agreed")

	a.get(head, "/api/waiting-clinic-consents").want(200).has("waiting_clinic_consents", 1)
	a.put(head, clinicConsentPath(version), headSays("agreed")).want(200)
	a.put(therapist, sessionPath(booked, "/record"), record).want(200).is("session.status", "recorded")
	a.check(a.db.TherapySession.GetX(ctx, booked).Status == therapysession.StatusRecorded, "the child didn't exercise")
}
