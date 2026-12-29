package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/therapistskill"
)

func (a *app) goals(reviewIn int) M {
	reviewOn := a.clinic.Today().AddDate(0, 0, reviewIn).Format(time.DateOnly)
	return M{
		"client_key": uuid.New(), "patient_wish": "Tự đi chợ",
		"goals": []M{{"activity": "Đi 50 mét", "measure": "Không cần người đỡ", "review_on": reviewOn}},
	}
}

func TestTheMainDoctorSetsTheGoals(t *testing.T) {
	a := newApp(t)
	p, therapist := a.treat(), a.therapist(therapistskill.SkillPhysical)
	p.assign(therapist, assignment.SkillPhysical)
	path, draft := p.path("/treatment-goals"), p.draft(a.technique("Tập ngồi"))

	body := a.goals(14)
	first := a.post(p.doctor, path, body).want(201).is("treatment_goals.status", "confirmed").
		is("treatment_goals.goals.0.activity", "Đi 50 mét").id("treatment_goals.id")
	again := a.post(p.doctor, path, body).want(201).id("treatment_goals.id")
	a.check(first == again && a.logged("treatment_goals.recorded") == 1, "the same key stored the goals twice")
	a.post(p.doctor, path, a.goals(0)).want(201).is("treatment_goals.version_no", 2)
	a.check(a.db.RoadmapVersion.GetX(ctx, draft).Status == roadmapversion.StatusDraft, "goals outdate the draft")

	a.post(p.doctor, path, a.goals(-1)).want(422)
	without := a.goals(14)
	without["goals"] = []M{}
	a.post(p.doctor, path, without).want(422)
	a.post(a.doctor(), path, a.goals(14)).want(403)
	a.post(a.person(deskMay...), path, a.goals(14)).want(403)
	a.post(therapist, path, a.goals(14)).want(403)
	a.get(therapist, path).want(200).has("treatment_goals", 2).is("treatment_goals.0.version_no", 2)
	a.get(a.doctor(), path).want(403)

	a.breakLog()
	a.post(p.doctor, path, a.goals(14)).want(500)
	a.check(a.db.TreatmentGoals.Query().CountX(ctx) == 2, "goals were stored without a log")
}

func TestACoveringDoctorOnlyProposesGoals(t *testing.T) {
	a := newApp(t)
	p, covering := a.treat(), a.doctor()
	visitID, path := p.arrived(&covering), p.path("/treatment-goals")
	a.post(covering, path, a.goals(14)).want(201).is("treatment_goals.status", "proposed")
	a.check(a.hears(p.doctor, "treatment_goals.proposed") == 1, "the main doctor doesn't know")
	a.check(a.logged("treatment_goals.proposed") == 1, "the proposal isn't logged")

	a.post(covering, p.path("/examinations"), p.examination(M{"visit_id": visitID})).want(201)
	a.post(covering, path, a.goals(14)).want(403)
	a.get(p.doctor, path).want(200).is("treatment_goals.0.status", "proposed").is("treatment_goals.0.recorded_by.id", covering.id)
}
