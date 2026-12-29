package api_test

import (
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/proposal"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
)

func (t *treated) unexamined() {
	t.db.StageAssessment.Delete().Where(stageassessment.EpisodeIDEQ(t.episode)).ExecX(ctx)
	t.db.ClinicalRecord.Delete().Where(clinicalrecord.EpisodeIDEQ(t.episode)).ExecX(ctx)
}

func TestTheDoctorSeesEverythingThatIsMissingAtOnce(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	options := p.path("/exercise-options")
	sitting := a.technique("Tập ngồi")
	a.group(care.FitSuitable, sitting)
	draft := func() response { return a.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(sitting))) }

	p.unexamined()
	a.get(p.doctor, options).want(200).has("missing", 2).is("missing.0.code", "missing_data").is("missing.1.code", "barthel_missing")

	onlyDiagnosis := M{
		"client_key": uuid.New(), "diagnosis": "Nhồi máu não", "is_stroke": true, "is_new_stroke_suspected": false,
		"findings": []M{}, "is_diagnosis_only": true, "affected_side": "left",
	}
	a.post(p.doctor, p.path("/examinations"), onlyDiagnosis).want(201)
	a.get(p.doctor, options).want(200).has("missing", 4).
		is("missing.0.code", "examination_incomplete").
		is("missing.0.message", "Lần khám chưa đủ mục bắt buộc: thời điểm khởi phát, thể đột quỵ.").
		is("missing.1.code", "not_outpatient_fit").is("missing.2.code", "missing_data").is("missing.3.code", "barthel_missing")
	draft().refused("examination_incomplete")

	a.post(p.doctor, p.path("/examinations"), p.examination(M{"outpatient_fitness": fitness(nil)})).want(201)
	a.get(p.doctor, options).want(200).has("missing", 0).is("blocked", nil)
	draft().want(201)
}

func TestAPatientWhoIsNotTreatedHereMissesOnlyThat(t *testing.T) {
	a := newApp(t)
	for code, change := range map[string]M{
		"new_stroke_suspected": suspected,
		"not_stroke":           {"is_stroke": false, "clinical_stage": nil, "stage_reason": nil, "barthel": nil},
	} {
		p := a.treat()
		a.post(p.doctor, p.path("/examinations"), p.examination(change)).want(201)
		a.get(p.doctor, p.path("/exercise-options")).want(200).has("missing", 1).is("missing.0.code", code)
	}
}

func TestAStageThatWaitsStopsDraftingUntilItIsConfirmed(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	p.score()
	sitting := a.technique("Tập ngồi")
	a.group(care.FitSuitable, sitting)
	draft := func() response { return a.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(sitting))) }

	latest := p.examinedBy(a.doctor(), false, "integration", "proposed")
	draft().refused("stage_proposed")
	a.put(p.doctor, "/api/examinations/"+latest.String()+"/clinical-stage", M{"confirmed": true}).want(200)
	draft().want(201)
}

func TestAcceptingAProposalNeedsWhatDraftingNeeds(t *testing.T) {
	p := newApp(t).treat()
	sent := p.sendRoadmapChange()
	p.db.StageAssessment.Update().ClearBarthel().ExecX(ctx)
	p.put(p.doctor, "/api/proposals/"+sent+"/decision", M{"accepted": true}).refused("barthel_missing")
	p.check(p.db.Proposal.GetX(ctx, uuid.MustParse(sent)).Status == proposal.StatusPending, "the proposal was decided")
	p.score()
	p.put(p.doctor, "/api/proposals/"+sent+"/decision", M{"accepted": true}).want(200)
}
