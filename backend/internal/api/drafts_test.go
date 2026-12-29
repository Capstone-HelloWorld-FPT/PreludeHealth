package api_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/proposal"
	"preludehealth/backend/ent/roadmapversion"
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

func drafting(t *testing.T) (*treated, uuid.UUID) {
	t.Helper()
	p := newApp(t).treat()
	p.scoredWhenExamined()
	sitting := p.technique("Tập ngồi")
	p.group(care.FitSuitable, sitting)
	return p, sitting
}

func itemsPath(version uuid.UUID) string {
	return "/api/roadmap-versions/" + version.String() + "/items"
}

func TestSavingADraftAgainKeepsTheVersionsBefore(t *testing.T) {
	p, sitting := drafting(t)
	dosed := func(dose string) M { return M{"technique_id": sitting, "dose": dose, "is_home": false} }
	first := p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(dosed("5 phút"))).want(201).id("roadmap.id")
	save := func(version uuid.UUID, dose string) response {
		return p.put(p.doctor, itemsPath(version), M{"items": []M{dosed(dose)}})
	}

	second := save(first, "10 phút").want(200).is("roadmap.version_no", 2).id("roadmap.id")
	third := save(second, "15 phút").want(200).is("roadmap.version_no", 3).id("roadmap.id")
	save(third, "15 phút").want(200).is("roadmap.id", third)
	save(second, "15 phút").want(200).is("roadmap.id", third)
	save(second, "20 phút").refused("wrong_state")

	p.get(p.doctor, p.path("/roadmap-versions")).want(200).has("versions", 3).
		is("versions.0.status", "draft").is("versions.1.status", "superseded").is("versions.2.status", "superseded").
		is("versions.1.items.0.dose", "10 phút").is("versions.2.items.0.dose", "5 phút")
	p.approve(second).refused("wrong_state")
	p.approve(third).want(200)
}

func TestSavingADraftAgainDoesNotMoveItsDeadline(t *testing.T) {
	p, sitting := drafting(t)
	p.set("pending_reminder_working_days", "2")
	head := p.person(headMay...)
	draft := p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(sitting))).want(201).id("roadmap.id")
	p.ahead = 7 * 24 * hours
	p.put(p.doctor, itemsPath(draft), M{"items": []M{{"technique_id": sitting, "is_home": false}}}).want(200)
	p.ahead += time.Hour
	p.noError(p.treatment().Remind(ctx))
	p.check(p.hears(p.doctor, "roadmap.draft_waiting") == 1, "the doctor wasn't reminded once")
	p.check(p.hears(head, "roadmap.draft_waiting") == 1, "the head wasn't told that it waits too long")
}

func TestADraftKeepsEveryGroupForTheDoctorOnly(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	of := a.useExercises()
	p.post(p.doctor, p.path("/examinations"), p.examination(M{
		"findings": answers(M{"orthostatic_hypotension": "yes", "keeps_balance": "no"}), "outpatient_fitness": fitness(nil),
	})).want(201)
	draft := p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(of["34"]))).want(201)
	version := draft.id("roadmap.id")

	groups := a.db.RoadmapVersion.GetX(ctx, version).ExerciseGroups
	kept := make(map[string]bool)
	for _, exercise := range groups {
		kept[exercise.Group] = true
		a.check(exercise.Name != "" && exercise.ProcedureNumber != "", "an exercise isn't named")
		a.check(exercise.Group == "suitable" || len(exercise.Reasons) > 0, "a group has no reason: "+exercise.Name)
	}
	a.check(kept["suitable"] && kept["locked"], "the exercises that weren't chosen are gone")
	draft.has("roadmap.exercise_groups", len(groups))

	path := "/api/roadmap-versions/" + version.String()
	p.approve(version).want(200).has("roadmap.items", 1)
	p.get(p.doctor, path).want(200).has("version.exercise_groups", len(groups))
	head, physio := a.person(headMay...), a.therapist("physical")
	p.assign(physio, "physical")
	for who, url := range map[*person]string{&head: path, &physio: p.path("/roadmap"), &p.account: p.path("/roadmap")} {
		body := a.get(*who, url).want(200).Body.String()
		a.check(!strings.Contains(body, "exercise_groups"), url+" shows how the exercises were grouped")
	}
}

func TestOnlyTheMainDoctorWritesDrafts(t *testing.T) {
	p, sitting := drafting(t)
	draft := p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(sitting))).want(201).id("roadmap.id")
	_, root := p.signUp(superAdmin)
	physio := p.therapist("physical")
	p.assign(physio, "physical")
	others := []string{root, p.person(headMay...).token, physio.token, p.account.token, p.app.doctor().token}

	before := p.logged("access.denied")
	for _, token := range others {
		p.send("GET", p.path("/exercise-options"), token, nil).want(403)
		p.send("GET", p.path("/exercise-sources?technique_ids="+sitting.String()), token, nil).want(403)
		p.send("POST", p.path("/roadmap-drafts"), token, p.newDraft(everyDay(sitting))).want(403)
		p.send("GET", "/api/roadmap-versions/"+draft.String(), token, nil).want(403)
		p.send("PUT", itemsPath(draft), token, M{"items": []M{everyDay(sitting)}}).want(403)
		p.send("PUT", "/api/roadmap-versions/"+draft.String()+"/decision", token, M{"approved": true}).want(403)
	}
	p.check(p.logged("access.denied") == before+6*len(others), "not every refusal was logged")
}

func TestTheDoctorHearsOfADraftOnce(t *testing.T) {
	p, sitting := drafting(t)
	draft := p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(sitting))).want(201).id("roadmap.id")
	p.put(p.doctor, itemsPath(draft), M{"items": []M{{"technique_id": sitting, "is_home": false}}}).want(200)
	p.check(p.hears(p.doctor, "roadmap.drafted") == 1, "the doctor wasn't told once")

	other := p.treat()
	other.scoredWhenExamined()
	other.breakLog()
	other.post(other.doctor, other.path("/roadmap-drafts"), other.newDraft(everyDay(sitting))).want(500)
	drafts := other.db.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(other.episode)).CountX(ctx)
	other.check(drafts == 0 && other.hears(other.doctor, "roadmap.drafted") == 0, "a draft or a notice was left behind")
}
