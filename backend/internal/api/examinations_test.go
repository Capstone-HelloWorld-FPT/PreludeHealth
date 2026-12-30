package api_test

import (
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/clinicalfinding"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
)

func (t *treated) examination(change M) M {
	body := M{
		"client_key": uuid.New(), "diagnosis": "Nhồi máu não", "is_stroke": true, "onset_at": t.clinic.Now().AddDate(0, 0, -30),
		"stroke_type": "ischemic", "affected_side": "left", "clinical_stage": "spastic", "stage_reason": "Trương lực cơ tăng",
		"is_new_stroke_suspected": false, "barthel": 50,
		"findings": []M{{"factor_code": "can_sit", "answer": "yes"}},
	}
	for key, value := range change {
		if value == nil {
			delete(body, key)
		} else {
			body[key] = value
		}
	}
	return body
}

func fitness(change M) M {
	body := M{
		"is_fit": true, "reason": "Ổn định", "comorbidities": []string{"Tăng huyết áp", " "}, "current_medicines": []string{},
		"no_discharge_paper_reason": "Người nhà làm mất",
	}
	for key, value := range change {
		body[key] = value
	}
	return body
}

// arrived is a visit of today whose patient has checked in.
func (t *treated) arrived(covering *person) uuid.UUID {
	slot := t.openSlot(t.doctor, time.Hour)
	create := t.db.Visit.Create().SetPatientID(t.patient.ID).SetEpisodeID(t.episode).SetDoctorID(t.doctor.id).
		SetKind(visit.KindFollowUp).SetStatus(visit.StatusCheckedIn).SetShiftID(slot.ShiftID).SetStartsAt(slot.StartsAt).
		SetEndsAt(slot.EndsAt).SetCreatedBy(t.doctor.id)
	if covering != nil {
		create.SetCoveringDoctorID(covering.id)
	}
	return create.SaveX(ctx).ID
}

func TestTheMainDoctorRecordsAnExamination(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	visitID, path := p.arrived(nil), p.path("/examinations")
	body := p.examination(M{"visit_id": visitID, "nihss": 4, "mrs": 2, "barthel": 55, "outpatient_fitness": fitness(nil)})

	made := a.post(p.doctor, path, body).want(201).
		is("examination.version_no", 2).is("examination.clinical_stage_status", "confirmed").
		is("examination.time_stage", "early_recovery").is("examination.barthel", 55).is("examination.is_emergency", false).
		has("examination.findings", 1).has("examination.outpatient_fitness.comorbidities", 1).id("examination.id")
	a.check(a.db.Visit.GetX(ctx, visitID).Status == visit.StatusCompleted, "the visit isn't completed")
	again := a.post(p.doctor, path, body).want(201).id("examination.id")
	a.check(again == made && a.logged("examination.recorded") == 1, "the same key recorded it twice")
	a.post(p.doctor, path, p.examination(M{"visit_id": visitID})).refused("wrong_state")

	a.get(p.doctor, path).want(200).has("examinations", 2).is("examinations.0.version_no", 2)
	a.get(a.doctor(), path).want(403)
	a.post(a.doctor(), path, p.examination(nil)).want(403)
	a.post(a.person(deskMay...), path, p.examination(nil)).want(403)
	a.get(a.person(headMay...), path).want(200)
	a.check(a.logged("record.viewed") == 1, "the head's view isn't logged")
}

func TestAnExaminationMustBeComplete(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	record := func(change M) response { return a.post(p.doctor, p.path("/examinations"), p.examination(change)) }
	for _, missing := range []string{"onset_at", "stroke_type", "affected_side", "clinical_stage", "stage_reason", "is_new_stroke_suspected"} {
		record(M{missing: nil}).want(422)
	}
	for _, wrong := range []M{
		{"onset_at": a.clinic.Now().Add(time.Hour)}, {"nihss": 43}, {"mrs": 7}, {"barthel": 52}, {"diagnosis": " "},
		{"stage_reason": " "}, {"barthel": 50, "fim": 17}, {"barthel": 50, "fim": 127}, {"barthel": nil, "fim": 80},
		{"time_stage_override": "chronic"}, {"time_stage_override": "hyperacute", "time_stage_reason": "Ghi đè"},
		{"is_stroke": false, "time_stage_override": "chronic", "time_stage_reason": "Ghi đè"},
		{"findings": []M{{"factor_code": "can_sit", "answer": "yes"}, {"factor_code": "can_sit", "answer": "no"}}},
		{"findings": []M{{"factor_code": "can_fly", "answer": "yes"}}}, {"visit_id": a.treat().arrived(nil)},
		{"outpatient_fitness": fitness(M{"no_discharge_paper_reason": " "})},
	} {
		record(wrong).want(422)
	}
	a.set("discharge_paper_required", "true")
	record(M{"outpatient_fitness": fitness(nil)}).want(422)
	described := M{"discharge_paper_issuer": "Bệnh viện A", "discharge_paper_date": "2020-01-31"}
	record(M{"outpatient_fitness": fitness(described)}).want(422)

	// Without a stroke there's nothing to stage, and nothing to treat.
	record(M{"is_stroke": false}).want(201).is("examination.clinical_stage", nil).is("examination.onset_at", nil)
	p.approve(p.draft(a.technique("Tập ngồi"))).refused("not_stroke")
}

func TestFindingsNameTheirRegion(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	path := p.path("/examinations")
	a.post(p.doctor, path, p.examination(M{"findings": []M{{"factor_code": "open_wound", "answer": "yes"}}})).want(422)
	findings := []M{
		{"factor_code": "muscle_strength", "answer": "graded", "body_region": "left_arm", "grade": 2},
		{"factor_code": "muscle_strength", "answer": "graded", "body_region": "right_arm", "grade": 5},
		{"factor_code": "unhealed_fracture", "answer": "yes", "body_region": "spine"},
		{"factor_code": "unhealed_fracture", "answer": "yes", "body_region": "pelvis"},
	}
	a.post(p.doctor, path, p.examination(M{"findings": findings})).want(201).has("examination.findings", 4).
		is("examination.findings.0.factor_code", "muscle_strength").is("examination.findings.2.factor_code", "unhealed_fracture")
	strengths := a.db.ClinicalFinding.Query().Where(clinicalfinding.FactorCodeEQ("muscle_strength")).AllX(ctx)
	grades := map[string]int{}
	for _, strength := range strengths {
		grades[*strength.BodyRegion] = *strength.Grade
	}
	a.check(grades["left_arm"] == 2 && grades["right_arm"] == 5, "the arms lost their own grades")
}

func TestADiagnosisAloneAllowsAnAssessmentOrder(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	path := p.path("/examinations")
	onlyDiagnosis := func(change M) M {
		body := M{"client_key": uuid.New(), "diagnosis": "Nhồi máu não", "is_stroke": true, "is_new_stroke_suspected": false,
			"findings": []M{}, "is_diagnosis_only": true}
		maps.Copy(body, change)
		return body
	}
	a.post(p.doctor, path, onlyDiagnosis(nil)).refused("wrong_state")

	a.db.StageAssessment.Delete().Where(stageassessment.EpisodeIDEQ(p.episode)).ExecX(ctx)
	a.db.ClinicalRecord.Delete().Where(clinicalrecord.EpisodeIDEQ(p.episode)).ExecX(ctx)
	order := M{"client_key": uuid.New(), "kind": "assessment", "skill": "physical"}
	a.post(p.doctor, p.path("/therapy-orders"), order).want(409)
	covering := a.doctor()
	a.post(covering, path, onlyDiagnosis(M{"visit_id": p.arrived(&covering)})).want(422)
	a.post(p.doctor, path, onlyDiagnosis(M{"visit_id": p.arrived(nil)})).want(422)
	a.post(p.doctor, path, onlyDiagnosis(M{"clinical_stage": "spastic"})).want(422)
	a.post(p.doctor, path, onlyDiagnosis(M{"is_diagnosis_only": false})).want(422)

	a.post(p.doctor, path, onlyDiagnosis(M{"affected_side": "left"})).want(201).is("examination.version_no", 1).
		is("examination.affected_side", "left").is("examination.time_stage", nil).is("examination.clinical_stage", nil)
	a.post(p.doctor, p.path("/therapy-orders"), order).want(201)
	a.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(a.technique("Tập ngồi")))).want(409)
	a.post(p.doctor, path, p.examination(nil)).want(201).is("examination.version_no", 2)
}

func TestAnEmergencyPausesTheRoadmap(t *testing.T) {
	a := newApp(t)
	for _, change := range []M{{"is_new_stroke_suspected": true}, {"onset_at": a.clinic.Now().Add(-3 * time.Hour)}} {
		p := a.treat()
		version := p.approved(a.technique("Tập ngồi"))
		path := p.path("/examinations")
		withFitness := M{"outpatient_fitness": fitness(nil)}
		for key, value := range change {
			withFitness[key] = value
		}
		a.post(p.doctor, path, p.examination(withFitness)).want(422)
		a.post(p.doctor, path, p.examination(change)).want(201).is("examination.is_emergency", true)
		a.check(a.db.RoadmapVersion.GetX(ctx, version).PausedAt != nil, "the roadmap still runs")
		a.delete(p.doctor, "/api/roadmap-versions/"+version.String()+"/pause").refused("new_stroke_suspected")

		a.post(p.doctor, path, p.examination(M{"outpatient_fitness": fitness(nil)})).want(201)
		a.delete(p.doctor, "/api/roadmap-versions/"+version.String()+"/pause").want(200)
	}
}

func TestACoveringDoctorOnlyProposesTheStage(t *testing.T) {
	a := newApp(t)
	p, covering := a.treat(), a.doctor()
	visitID, path := p.arrived(&covering), p.path("/examinations")
	change := M{"visit_id": visitID, "clinical_stage": "integration"}

	a.post(covering, path, p.examination(M{"clinical_stage": "integration"})).want(422)
	a.post(covering, path, p.examination(M{"visit_id": visitID, "outpatient_fitness": fitness(nil)})).want(422)
	id := a.post(covering, path, p.examination(change)).want(201).is("examination.clinical_stage_status", "proposed").id("examination.id")
	stage, err := care.ConfirmedStage(ctx, a.db, p.episode)
	a.noError(err)
	a.check(stage == "spastic" && a.hears(p.doctor, "examination.covered") == 1, "the main doctor didn't get to decide")
	// The visit is over, and with it their access.
	a.get(covering, path).want(403)

	a.get(p.doctor, "/api/me/waiting-decisions").want(200).has("clinical_stages", 1)
	a.put(p.doctor, "/api/examinations/"+id.String()+"/clinical-stage", M{"confirmed": true}).want(200)
}

func TestANewStageAsksForAReview(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	version := p.approved(a.technique("Tập ngồi"))
	draft := p.draft(a.technique("Tập đứng"))
	a.post(p.doctor, p.path("/examinations"), p.examination(nil)).want(201)
	a.check(a.db.RoadmapVersion.GetX(ctx, draft).Status == roadmapversion.StatusOutdated, "the draft is still open")
	a.get(p.doctor, p.path("/roadmap-versions")).want(200).is("versions.0.has_newer_examination", true)
	a.check(a.logged("stage.changed") == 0, "the same stage counts as a change")
	a.post(p.doctor, p.path("/examinations"), p.examination(M{"clinical_stage": "integration"})).want(201)
	a.check(a.db.RoadmapVersion.GetX(ctx, version).NeedsReviewAt != nil, "nobody has to look at the roadmap")
}
