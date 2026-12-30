package api_test

import (
	"sync"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func deciding(t *testing.T) *treated {
	p := newApp(t).treat()
	p.clinic.DecisionMakers = patients.DecisionMakers{Clock: p.clinic.Clock}
	p.patient.Update().ClearContactName().ExecX(ctx)
	p.fakes.SigningCodes = map[uuid.UUID]string{p.patient.ID: "123456"}
	return p
}

func (t *treated) about(rest string) string { return "/api/patients/" + t.patient.ID.String() + rest }

func (t *treated) assess(who person, canDecide bool) response {
	t.Helper()
	body := M{"client_key": uuid.New(), "can_decide": canDecide, "reason": "Trả lời đúng các câu hỏi"}
	return t.post(who, t.about("/capacity-assessments"), body)
}

func (t *treated) openCalls(kind calltask.Kind) int {
	return t.db.CallTask.Query().Where(calltask.PatientIDEQ(t.patient.ID), calltask.KindEQ(kind), calltask.DoneAtIsNil()).CountX(ctx)
}

func (t *treated) covered() (person, uuid.UUID) {
	cover := t.app.doctor()
	return cover, t.arrived(&cover)
}

func TestTheReceptionOnlyFlagsAndADoctorAssesses(t *testing.T) {
	p := deciding(t)
	desk := p.person(registrarMay...)
	p.put(desk, p.about("/capacity-flag"), M{}).want(200).
		is("patient.decision_maker.kind", "nobody").is("patient.decision_maker.is_capacity_pending", true)
	p.check(p.logged("patient.capacity_flagged") == 1, "flagging wasn't logged once")
	p.assess(desk, true).want(403)
	p.put(p.doctor, p.about("/capacity-flag"), M{}).want(403)

	path := p.path("/examinations")
	p.post(p.doctor, path, p.examination(nil)).refused("capacity_pending")
	p.post(p.doctor, path, p.examination(M{"is_new_stroke_suspected": true, "outpatient_fitness": nil})).want(201)
	p.assess(p.doctor, true).want(201).is("capacity_assessment.assessed_by.id", p.doctor.id)
	p.post(p.doctor, path, p.examination(nil)).want(201)
	p.check(p.openCalls(calltask.KindSignAgain) == 0, "nobody else had signed")

	p.get(p.doctor, p.about("/capacity-assessments")).want(200).has("capacity_assessments", 1)
	p.get(desk, p.about("/capacity-assessments")).want(403)
	p.get(p.person(rbac.RoadmapsViewAll), p.about("/capacity-assessments")).want(200)
	p.check(p.logged("record.viewed") > 0, "an outsider's view wasn't logged")
}

func TestACoveringDoctorAssessesOnlyDuringTheVisit(t *testing.T) {
	p := deciding(t)
	cover, visitID := p.covered()
	p.assess(cover, false).want(201)
	p.check(p.hears(p.doctor, "patient.capacity_assessed") == 1, "the main doctor wasn't told")
	p.check(p.openCalls(calltask.KindFindRepresentative) == 1, "nobody looks for a representative")
	p.check(*p.db.CapacityAssessment.Query().OnlyX(ctx).VisitID == visitID, "the visit wasn't stored")

	p.db.Visit.UpdateOneID(visitID).SetStatus(visit.StatusCompleted).ExecX(ctx)
	p.assess(cover, true).want(403)
	p.assess(p.doctor, true).want(201)
	p.get(p.doctor, p.about("/capacity-assessments")).want(200).has("capacity_assessments", 2).
		is("capacity_assessments.0.can_decide", true)
	p.check(p.openCalls(calltask.KindFindRepresentative) == 0, "a representative is still looked for")
}

func TestAChildIsNotAssessed(t *testing.T) {
	p := deciding(t)
	p.patient.Update().SetDateOfBirth(p.clinic.Today().AddDate(-10, 0, 0)).ExecX(ctx)
	p.assess(p.doctor, true).refused("under_age")
	p.put(p.person(registrarMay...), p.about("/capacity-flag"), M{}).refused("under_age")
	p.post(p.doctor, p.path("/examinations"), p.examination(nil)).want(201)
}

func TestAGuardianStaysUntilThePapersChange(t *testing.T) {
	p := deciding(t)
	p.db.Representative.Create().SetPatientID(p.patient.ID).SetFullName("Trần Bình").SetKind(representative.KindLegal).
		SetPaperKind(representative.PaperKindCourtDecision).ExecX(ctx)
	p.assess(p.doctor, true).refused("court_decision")
}

func TestThePatientSignsAgainOnceTheyCanDecide(t *testing.T) {
	p := deciding(t)
	agreed := p.clinic.Now()
	p.patient.Update().SetAppAgreedAt(agreed).ExecX(ctx)
	p.assess(p.doctor, false).want(201)
	named := p.db.Representative.Create().SetPatientID(p.patient.ID).SetFullName("Trần Bình").
		SetKind(representative.KindFamilyChosen).SetPaperKind(representative.PaperKindFamilyLetter).SaveX(ctx)
	version := p.approved(p.technique("Tập ngồi"))
	p.agree(version)
	p.get(p.doctor, p.path("/roadmap")).want(200).is("is_treatment_agreed", true)

	p.assess(p.doctor, true).want(201)
	ended := p.db.Representative.GetX(ctx, named.ID)
	p.check(ended.EndedAt != nil && *ended.EndReason == representative.EndReasonPatientDecides, "the representative still decides")
	p.check(p.logged("patient.control_switched") == 2, "the switches weren't logged")
	p.check(p.openCalls(calltask.KindSignAgain) == 1, "nobody asks the patient to sign")
	p.get(p.doctor, p.path("/roadmap")).want(200).is("is_treatment_agreed", false)
	p.check(p.db.Patient.GetX(ctx, p.patient.ID).AppAgreedAt.Equal(agreed), "their own choice was changed")

	p.agree(version)
	p.get(p.doctor, p.path("/roadmap")).want(200).is("is_treatment_agreed", true)
	p.check(p.openCalls(calltask.KindSignAgain) == 0, "the patient signed already")
}

func TestSomebodyWhoTurns18IsFlaggedOnce(t *testing.T) {
	p := deciding(t)
	desk := p.person(registrarMay...)
	p.patient.Update().SetDateOfBirth(p.clinic.Today().AddDate(-18, 0, 1)).ExecX(ctx)
	remind := (&patients.Feature{Clinic: p.clinic}).RemindTurned18
	p.noError(remind(ctx))
	p.check(p.hears(p.doctor, "patient.turned_18") == 0, "they are 17")

	p.ahead += 24 * hours
	p.noError(remind(ctx))
	p.noError(remind(ctx))
	p.check(p.hears(p.doctor, "patient.turned_18") == 1, "the main doctor wasn't told once")
	p.check(p.hears(desk, "patient.turned_18") == 1, "the reception wasn't told once")
	p.assess(p.doctor, true).want(201)
	p.noError(remind(ctx))
	p.check(p.hears(p.doctor, "patient.turned_18") == 1, "they were assessed already")
}

func TestAssessingAndSigningWaitForEachOther(t *testing.T) {
	p := deciding(t)
	p.patient.Update().SetContactName("Trần Bình").ExecX(ctx)
	version := p.approved(p.technique("Tập ngồi"))
	var both sync.WaitGroup
	both.Go(func() { p.assess(p.doctor, true).want(201) })
	both.Go(func() { p.agree(version) })
	both.Wait()

	consent := p.db.TreatmentConsent.Query().OnlyX(ctx)
	isPatients := string(consent.DeciderKind) == string(care.PatientDecides)
	p.get(p.doctor, p.path("/roadmap")).want(200).is("is_treatment_agreed", isPatients)
	p.check((p.openCalls(calltask.KindSignAgain) == 0) == isPatients, "the call doesn't match who signed")
}

func (t *treated) agree(version uuid.UUID) {
	t.Helper()
	t.consent(t.doctor, version, byCode(t, "agreed")).want(201)
}
