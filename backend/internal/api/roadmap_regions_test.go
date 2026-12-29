package api_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/exerciselock"
	"preludehealth/backend/ent/roadmapitem"
)

func on(limb string, item M) M {
	item["body_region"] = limb
	return item
}

func withDose(dose string, item M) M {
	item["dose"] = dose
	return item
}

func weakIn(limb string) []M {
	findings := answers(nil)
	for _, finding := range findings {
		if finding["factor_code"] == "muscle_strength" && finding["body_region"] == limb {
			finding["grade"] = 2
		}
	}
	return findings
}

func (t *treated) examineWith(findings []M) {
	t.Helper()
	body := t.examination(M{"findings": findings, "outpatient_fitness": fitness(nil)})
	t.post(t.doctor, t.path("/examinations"), body).want(201)
}

func (t *treated) itemsOf(version uuid.UUID) []*ent.RoadmapItem {
	return t.db.RoadmapItem.Query().Where(roadmapitem.RoadmapVersionIDEQ(version)).
		Order(ent.Asc(roadmapitem.FieldPosition)).AllX(ctx)
}

func TestAnExerciseIsOfferedForEachLimb(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	resisted := a.useExercises("53")["53"].String()
	p.examineWith(weakIn("right_arm"))

	options := p.get(p.doctor, p.path("/exercise-options")).want(200).has("options", 10)
	groups := map[string]string{}
	for i := range 10 {
		at := func(field string) string { return fmt.Sprintf("options.%d.%s", i, field) }
		if options.get(at("technique_id")) != resisted {
			options.is(at("body_region"), "")
			continue
		}
		limb := options.get(at("body_region")).(string)
		groups[limb] = options.get(at("group")).(string)
		options.is(at("procedure_number"), "53")
		if limb == "right_arm" {
			options.is(at("name"), "Vận động có kháng trở, tay phải").is(at("causes.0.kind"), "lock").
				is(at("causes.0.factor_code"), "muscle_strength").is(at("causes.0.body_region"), "right_arm").
				is(at("causes.0.grade"), 2)
		}
	}
	a.check(len(groups) == 4 && groups["right_arm"] == "locked" && groups["left_arm"] == "suitable", fmt.Sprint(groups))
}

func TestOneExerciseHasItsOwnDoseAndLockOnEachLimb(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	resisted := a.useExercises("53")["53"]
	version := p.inTraining(
		on("right_arm", withDose("1 kg", everyDay(resisted))),
		on("right_leg", withDose("3 kg", everyDay(resisted))),
	)
	p.get(p.account, p.path("/roadmap")).want(200).has("roadmap.items", 2).
		is("roadmap.items.0.body_region", "right_arm").is("roadmap.items.0.dose", "1 kg").
		is("roadmap.items.1.name", "Vận động có kháng trở, chân phải").is("roadmap.items.1.dose", "3 kg")

	p.examineWith(weakIn("right_arm"))
	items := p.itemsOf(version)
	lock := a.db.ExerciseLock.Query().OnlyX(ctx)
	a.check(lock.RoadmapItemID == items[0].ID, "another limb than the weak one was locked")

	entry := a.db.AccessLog.Query().Where(accesslog.ActionEQ("exercise.locked")).OnlyX(ctx)
	a.check(entry.Metadata["technique_code"] == "53" && entry.Metadata["body_region"] == "right_arm", fmt.Sprint(entry.Metadata))
	a.check(fmt.Sprint(entry.Metadata["factor_codes"]) == "[muscle_strength]", fmt.Sprint(entry.Metadata))
	for key := range entry.Metadata {
		a.check(!strings.Contains(key, "grade") && !strings.Contains(key, "value"), "the log has what was examined: "+key)
	}
}

func TestADraftSaysWhichLimbAnExerciseIsFor(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	of := a.useExercises("53")
	p.examineWith(weakIn("right_arm"))
	path := p.path("/roadmap-drafts")

	p.post(p.doctor, path, p.newDraft(everyDay(of["53"]))).want(422)
	p.post(p.doctor, path, p.newDraft(on("left_arm", everyDay(of["34"])))).want(422)
	p.post(p.doctor, path, p.newDraft(on("left_arm", everyDay(of["53"])), on("left_arm", everyDay(of["53"])))).want(422)
	p.post(p.doctor, path, p.newDraft(on("right_arm", everyDay(of["53"])))).refused("exercise_not_allowed")
	p.post(p.doctor, path, p.newDraft(on("left_arm", everyDay(of["53"])), on("left_leg", everyDay(of["53"])))).want(201)
}

func TestATherapistProposesAnExerciseForOneLimb(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	of := a.useExercises("53")
	p.inTraining(everyDay(of["34"]))
	p.examineWith(weakIn("right_arm"))
	physio, path := a.therapist("physical"), p.path("/proposals")
	p.assign(physio, "physical")
	add := func(change M) M {
		change["action"], change["technique_id"] = "add", of["53"]
		return newChange(change)
	}

	p.post(physio, path, add(on("right_arm", M{}))).refused("exercise_not_allowed")
	sent := p.post(physio, path, add(on("left_arm", M{}))).want(201).
		is("proposal.changes.0.name", "Vận động có kháng trở, tay trái").id("proposal.id")
	p.put(p.doctor, "/api/proposals/"+sent.String()+"/decision", M{"accepted": false, "reason": "Chưa cần"}).want(200)

	sent = p.post(physio, path, add(M{})).want(201).is("proposal.changes.0.body_region", "").id("proposal.id")
	draft := p.put(p.doctor, "/api/proposals/"+sent.String()+"/decision", M{"accepted": true}).want(200).id("draft_id")
	p.approve(draft).refused("region_missing")
	items := "/api/roadmap-versions/" + draft.String() + "/items"
	p.put(p.doctor, items, M{"items": []M{everyDay(of["34"]), on("left_arm", everyDay(of["53"]))}}).want(200)
	p.approve(draft).want(200)
}

func TestTheDoctorAcceptsAChangeForOneLimbOnly(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	resisted := a.useExercises("53")["53"]
	p.inTraining(on("right_arm", everyDay(resisted)), on("right_leg", everyDay(resisted)))
	physio, path := a.therapist("physical"), p.path("/proposals")
	p.assign(physio, "physical")
	remove := func(limb string) M { return on(limb, M{"action": "remove", "technique_id": resisted}) }

	p.post(physio, path, newChange(M{"action": "remove", "technique_id": resisted})).want(422)
	p.post(physio, path, newChange(remove("left_arm"))).want(422)
	p.post(physio, path, newChange(remove("right_arm"), remove("right_arm"))).want(422)
	sent := p.post(physio, path, newChange(remove("right_arm"), remove("right_leg"))).want(201).id("proposal.id")

	decision := "/api/proposals/" + sent.String() + "/decision"
	p.put(p.doctor, decision, M{"accepted": true, "accepted_technique_ids": []uuid.UUID{resisted}}).want(422)
	p.put(p.doctor, decision, M{"accepted": true, "accepted_changes": []M{}}).want(422)
	accepted := []M{on("right_arm", M{"technique_id": resisted})}
	draft := p.put(p.doctor, decision, M{"accepted": true, "accepted_changes": accepted}).want(200).id("draft_id")
	left := p.itemsOf(draft)
	a.check(len(left) == 1 && left[0].BodyRegion == "right_leg", "the leg wasn't left alone")
}

func TestAnotherLimbNeedsConsentAgainAndKeepsAlertLocksApart(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	resisted := a.useExercises("53")["53"]
	running := p.inTraining(on("right_arm", everyDay(resisted)))
	a.db.ExerciseLock.Create().SetPatientID(p.patient.ID).SetRoadmapItemID(p.itemsOf(running)[0].ID).
		SetReason(exerciselock.ReasonAlert).SetIsHomeOnly(false).SetLockedAt(a.clinic.Now()).ExecX(ctx)

	same := p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(on("right_arm", everyDay(resisted)))).want(201).id("roadmap.id")
	p.approve(same).want(200)
	p.get(p.account, p.path("/roadmap")).want(200).is("is_treatment_agreed", true)

	wider := p.newDraft(on("left_arm", everyDay(resisted)), on("right_arm", everyDay(resisted)))
	version := p.post(p.doctor, p.path("/roadmap-drafts"), wider).want(201).id("roadmap.id")
	p.get(p.doctor, "/api/roadmap-versions/"+version.String()).want(200).
		is("changes_from_current.added.0", "Vận động có kháng trở, tay trái").has("changes_from_current.changed", 0)
	p.approve(version).want(200)
	p.get(p.account, p.path("/roadmap")).want(200).is("is_treatment_agreed", false).
		is("roadmap.items.0.is_locked", false).is("roadmap.items.1.is_locked", true)
}
