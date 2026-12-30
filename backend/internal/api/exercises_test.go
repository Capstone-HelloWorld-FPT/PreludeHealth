package api_test

import (
	"preludehealth/backend/internal/platform/rbac"
	"slices"
	"strconv"
	"testing"

	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/features/exercises"
)

func (a *app) exercisePath(code string) string {
	return "/api/exercises/" + a.db.Technique.Query().Where(technique.CodeEQ(code)).OnlyIDX(ctx).String() + "/review"
}

func TestOnlyTheHeadOfDepartmentApprovesTheRulesThatRunNow(t *testing.T) {
	a := newClinicApp(t)
	head, path := a.person(append(slices.Clone(headMay), rbac.ComplaintsClinicalAnswer)...), a.exercisePath("36")
	for _, somebody := range []person{a.person(deskMay...), a.therapist("physical"), a.doctor()} {
		a.send("PUT", path, somebody.token, M{"approved": true, "rules_version": 1}).want(403)
	}
	a.send("PUT", path, head.token, M{"approved": true}).refused("wrong_state")
	a.send("PUT", path, head.token, M{"approved": true, "rules_version": 2}).refused("wrong_state")
	a.put(head, path, M{"approved": true, "rules_version": 1}).want(200).is("exercise.is_active", true).
		is("exercise.needs_new_review", false).is("exercise.procedure_number", "36").is("exercise.prerequisites.0.code", "35").
		is("exercise.reviewed_by_title", "head")
	a.put(head, path, M{"approved": false}).want(200).is("exercise.is_active", false)
}

func TestSomebodyWellSuitsTheWholeTable(t *testing.T) {
	a := newClinicApp(t)
	p, head := a.treat(), a.person(headMay...)
	for _, offered := range a.db.Technique.Query().AllX(ctx) {
		approval := M{"approved": true, "rules_version": exercises.RulesVersion(offered.Code)}
		a.put(head, "/api/exercises/"+offered.ID.String()+"/review", approval).want(200)
	}
	p.post(p.doctor, p.path("/examinations"), p.examination(M{"findings": answers(nil), "outpatient_fitness": fitness(nil)})).want(201)
	options := p.get(p.doctor, p.path("/exercise-options")).want(200).has("options", 47)
	for i := range 47 {
		options.is("options."+strconv.Itoa(i)+".group", "suitable")
	}
}

func TestAChangedRuleWaitsForTheHeadOfDepartment(t *testing.T) {
	a := newClinicApp(t)
	p, head := a.treat(), a.person(headMay...)
	of := a.useExercises()
	p.inTraining(everyDay(of["34"]), everyDay(of["36"]))
	a.db.Technique.Update().Where(technique.CodeIn("34", "36")).SetApprovedRulesVersion(0).ExecX(ctx)

	a.get(head, "/api/exercises").want(200).is("exercises.1.code", "34").is("exercises.1.needs_new_review", true)
	p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(of["34"]))).refused("missing_data")
	examine := func(changes M) {
		body := p.examination(M{"findings": answers(changes), "outpatient_fitness": fitness(nil)})
		p.post(p.doctor, p.path("/examinations"), body).want(201)
	}
	examine(nil)
	a.check(a.db.ExerciseLock.Query().CountX(ctx) == 0, "a changed rule locked an exercise in use")
	examine(M{"orthostatic_hypotension": "yes"})
	lock := a.db.ExerciseLock.Query().WithRoadmapItem().OnlyX(ctx)
	a.check(lock.Edges.RoadmapItem.TechniqueID == of["36"], "what the new rule rules out wasn't locked at once")

	a.put(head, a.exercisePath("34"), M{"approved": true, "rules_version": 1}).want(200).is("exercise.needs_new_review", false)
	p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(of["34"]))).want(201)
}
