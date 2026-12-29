package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/therapistskill"
)

func (t *treated) needsReview(version uuid.UUID) bool {
	return t.db.RoadmapVersion.GetX(ctx, version).NeedsReviewAt != nil
}

func TestAnUnknownHourMeansItMayBeFresh(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	path := p.path("/examinations")
	yesterday := M{"onset_at": a.clinic.Now().AddDate(0, 0, -1), "onset_hour_unknown": true}
	a.post(p.doctor, path, p.examination(M{
		"onset_at": yesterday["onset_at"], "onset_hour_unknown": true, "outpatient_fitness": fitness(nil),
	})).want(422)
	a.post(p.doctor, path, p.examination(yesterday)).want(201).is("examination.time_stage", "hyperacute").
		is("examination.is_time_stage_uncertain", true).is("examination.is_emergency", true).is("examination.onset_hour_unknown", true)

	twoDaysAgo := M{"onset_at": a.clinic.Now().AddDate(0, 0, -2), "onset_hour_unknown": true, "outpatient_fitness": fitness(nil)}
	a.post(p.doctor, path, p.examination(twoDaysAgo)).want(201).is("examination.time_stage", "early_recovery").
		is("examination.is_time_stage_uncertain", false).is("examination.is_emergency", false)

	tonight := M{"onset_at": a.clinic.Today().Add(16*time.Hour + 59*time.Minute), "onset_hour_unknown": true}
	a.post(p.doctor, path, p.examination(tonight)).want(201)
}

func TestANewTimeStageAsksForAReview(t *testing.T) {
	a := newApp(t)
	for _, isCovered := range []bool{false, true} {
		p, therapist := a.treat(), a.therapist(therapistskill.SkillPhysical)
		p.assign(therapist, assignment.SkillPhysical)
		path, onset := p.path("/examinations"), a.clinic.Now().AddDate(0, 0, -30)
		a.post(p.doctor, path, p.examination(M{"onset_at": onset, "outpatient_fitness": fitness(nil)})).want(201).
			is("examination.time_stage", "early_recovery")
		version := p.approved(a.technique("Tập ngồi"))
		a.check(!p.needsReview(version), "the roadmap needs a review from the start")
		heard := a.hears(therapist, "examination.stage_changed")

		a.ahead += 100 * 24 * time.Hour
		who, change := p.doctor, M{"onset_at": onset}
		if isCovered {
			who = a.doctor()
			change["visit_id"] = p.arrived(&who)
		}
		a.post(who, path, p.examination(change)).want(201).is("examination.time_stage", "late_recovery")
		a.check(p.needsReview(version), "nobody has to look at the roadmap")
		a.check(a.hears(therapist, "examination.stage_changed") == heard+1, "the therapist wasn't told once")
		if isCovered {
			a.check(a.hears(p.doctor, "examination.covered") == 1, "the main doctor doesn't know about the examination")
			a.get(p.doctor, "/api/me/waiting-decisions").want(200).has("clinical_stages", 1).has("time_stages", 0)
		}
	}
}

func TestADoctorOverridesTheTimeStage(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	path, onset := p.path("/examinations"), a.clinic.Now().Add(-3*time.Hour)
	override := M{"onset_at": onset, "time_stage_override": "early_recovery", "time_stage_reason": "Bệnh viện đã xác nhận"}
	a.post(p.doctor, path, p.examination(override)).want(201).
		is("examination.time_stage", "early_recovery").is("examination.time_stage_source", "override").
		is("examination.time_stage_reason", "Bệnh viện đã xác nhận").is("examination.stage_reason", "Trương lực cơ tăng").
		is("examination.time_stage_proposal", nil).is("examination.is_emergency", true)
	a.check(a.logged("time_stage.overridden") == 1, "the override isn't logged")

	covering := a.doctor()
	a.post(covering, path, p.examination(M{"onset_at": onset, "visit_id": p.arrived(&covering)})).want(201).
		is("examination.time_stage", "early_recovery").is("examination.time_stage_source", "override")
	a.check(a.logged("time_stage.overridden") == 1, "the covering doctor is said to have overridden it")

	a.post(p.doctor, path, p.examination(M{"onset_at": onset})).want(201).
		is("examination.time_stage", "hyperacute").is("examination.time_stage_source", "auto").is("examination.time_stage_reason", nil)
}

func TestACoveringDoctorOnlyProposesTheTimeStage(t *testing.T) {
	a := newApp(t)
	p, therapist := a.treat(), a.therapist(therapistskill.SkillPhysical)
	p.assign(therapist, assignment.SkillPhysical)
	path, onset := p.path("/examinations"), a.clinic.Now().AddDate(0, 0, -30)
	a.post(p.doctor, path, p.examination(M{"onset_at": onset, "outpatient_fitness": fitness(nil)})).want(201)
	version := p.approved(a.technique("Tập ngồi"))
	propose := func() (person, string) {
		covering := a.doctor()
		id := a.post(covering, path, p.examination(M{
			"onset_at": onset, "visit_id": p.arrived(&covering), "time_stage_override": "chronic", "time_stage_reason": "Có đột quỵ cũ",
		})).want(201).is("examination.time_stage", "early_recovery").is("examination.time_stage_source", "auto").
			is("examination.time_stage_proposal.time_stage", "chronic").is("examination.time_stage_proposal.status", "proposed").
			id("examination.id")
		return covering, "/api/examinations/" + id.String() + "/time-stage"
	}

	first, firstPath := propose()
	a.check(!p.needsReview(version) && a.hears(therapist, "examination.stage_changed") == 0, "a proposal already counts")
	a.get(p.doctor, "/api/me/waiting-decisions").want(200).has("time_stages", 1).
		is("time_stages.0.proposed_by.id", first.id).is("time_stages.0.reason", "Có đột quỵ cũ")
	a.put(first, firstPath, M{"confirmed": true}).want(403)
	a.put(p.doctor, firstPath, M{"confirmed": false}).want(422)

	second, secondPath := propose()
	a.put(p.doctor, firstPath, M{"confirmed": true}).refused("wrong_state")
	a.put(p.doctor, secondPath, M{"confirmed": true}).want(200).is("examination.time_stage", "chronic").
		is("examination.time_stage_source", "override").is("examination.time_stage_reason", "Có đột quỵ cũ").
		is("examination.time_stage_proposal.status", "confirmed")
	a.put(p.doctor, secondPath, M{"confirmed": true}).want(200)
	a.put(p.doctor, secondPath, M{"confirmed": false, "reason": "Nhầm"}).refused("wrong_state")
	a.check(p.needsReview(version) && a.hears(therapist, "examination.stage_changed") == 1, "the new stage changed nothing")
	a.check(a.hears(second, "examination.stage_decided") == 1, "the covering doctor doesn't know")
	a.get(p.doctor, "/api/me/waiting-decisions").want(200).has("time_stages", 0).has("clinical_stages", 1)

	a.post(p.doctor, path, p.examination(M{"onset_at": onset})).want(201)
	_, thirdPath := propose()
	a.put(p.doctor, thirdPath, M{"confirmed": false, "reason": "Đột quỵ cũ không liên quan"}).want(200).
		is("examination.time_stage", "early_recovery").is("examination.time_stage_proposal.status", "rejected").
		is("examination.time_stage_proposal.decision_reason", "Đột quỵ cũ không liên quan")
}

func TestConfirmingTheSameStageChangesNothing(t *testing.T) {
	a := newApp(t)
	p, covering := a.treat(), a.doctor()
	version := p.approved(a.technique("Tập ngồi"))
	id := a.post(covering, p.path("/examinations"), p.examination(M{"visit_id": p.arrived(&covering)})).want(201).id("examination.id")
	a.put(p.doctor, "/api/examinations/"+id.String()+"/clinical-stage", M{"confirmed": true}).want(200).
		is("examination.clinical_stage_status", "confirmed")
	a.check(!p.needsReview(version) && a.logged("stage.changed") == 0, "the same stage counts as a change")
	a.check(a.logged("stage.proposed") == 1 && a.logged("stage.confirmed") == 1, "who confirmed the stage isn't logged")
}
