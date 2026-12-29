package api_test

import (
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
)

var suspected = M{"is_new_stroke_suspected": true}

func transferPath(examination uuid.UUID) string {
	return "/api/examinations/" + examination.String() + "/hospital-transfer"
}

func TestAnEmergencyReachesTheMainDoctorWithoutARoadmap(t *testing.T) {
	a := newApp(t)
	p, covering := a.treat(), a.doctor()
	path := p.path("/examinations")

	body := p.examination(suspected)
	a.post(p.doctor, path, body).want(201).is("examination.is_emergency", true)
	a.post(p.doctor, path, body).want(201)
	a.check(a.hears(p.doctor, "examination.emergency") == 1, "the main doctor should hear of it once")
	a.check(a.logged("examination.emergency_found") == 1, "it should be logged once")

	a.post(p.doctor, path, p.examination(nil)).want(201)
	a.check(a.hears(p.doctor, "examination.emergency") == 1, "an ordinary examination raised the alarm")

	byCovering := M{"is_new_stroke_suspected": true, "visit_id": p.arrived(&covering)}
	a.post(covering, path, p.examination(byCovering)).want(201)
	a.check(a.hears(p.doctor, "examination.emergency") == 2, "the main doctor doesn't know what the covering doctor found")
}

func TestSomebodyPhonesAPatientWhoMustStopExercising(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	version := p.approved(a.technique("Tập ngồi"))
	pause := "/api/roadmap-versions/" + version.String() + "/pause"
	a.fakes.AppUsers = nil

	a.post(p.doctor, p.path("/examinations"), p.examination(suspected)).want(201)
	a.check(a.openCalls(calltask.KindStopExercising) == 1, "nobody phones the patient")
	a.post(p.doctor, p.path("/examinations"), p.examination(suspected)).want(201)
	a.check(a.openCalls(calltask.KindStopExercising) == 1, "the same call is open twice")

	a.post(p.doctor, p.path("/examinations"), p.examination(M{"outpatient_fitness": fitness(nil)})).want(201)
	a.delete(p.doctor, pause).want(200)
	a.check(a.openCalls(calltask.KindStopExercising) == 0, "the patient is still told to stop")
}

func TestNobodyTrainsWhileTheRoadmapIsPaused(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	p.inTraining(everyDay(a.useExercises()["34"]))
	exercise := a.get(p.account, "/api/me/exercises").want(200).id("exercises.0.id")

	a.post(p.doctor, p.path("/examinations"), p.examination(suspected)).want(201)
	a.get(p.account, "/api/me/exercises").want(200).is("state", "paused")
	done := M{"client_key": uuid.New(), "result": "done"}
	a.post(p.account, "/api/me/exercises/"+exercise.String()+"/results", done).refused("roadmap_paused")
}

func TestWhoeverFoundTheEmergencyRecordsTheTransfer(t *testing.T) {
	p := treatWithNumbers(t)
	covering, physio, stranger := p.app.doctor(), p.therapist("physical"), p.app.doctor()
	p.approved(p.technique("Tập ngồi"))
	p.assign(physio, "physical")
	session := p.session(p.order("therapy"), p.openSlot(physio, 26*hours))
	path := p.path("/examinations")

	calm := p.post(p.doctor, path, p.examination(nil)).want(201).id("examination.id")
	p.put(p.doctor, transferPath(calm), nil).refused("wrong_state")

	body := p.examination(M{"is_new_stroke_suspected": true, "visit_id": p.arrived(&covering)})
	found := p.post(covering, path, body).want(201).id("examination.id")
	for _, other := range []person{stranger, physio, p.account} {
		p.put(other, transferPath(found), nil).want(403)
	}
	p.put(covering, transferPath(found), nil).want(204)
	p.put(covering, transferPath(found), nil).want(204)
	p.put(p.doctor, transferPath(found), nil).want(204)
	p.check(p.logged("episode.hospital_stay_started") == 1, "the stay should start once")
	p.check(p.hears(p.doctor, "episode.hospital_stay") == 1, "the main doctor doesn't know where the patient is")
	p.check(p.db.TreatmentEpisode.GetX(ctx, p.episode).HospitalizedAt != nil, "nobody recorded the stay")
	p.check(p.db.TherapySession.GetX(ctx, session).Status == therapysession.StatusCancelled, "the session is still booked")
	p.get(covering, path).want(403)
}

func TestOnlyTheLatestEmergencyCanBeTransferred(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	path := p.path("/examinations")
	earlier := a.post(p.doctor, path, p.examination(suspected)).want(201).id("examination.id")
	latest := a.post(p.doctor, path, p.examination(suspected)).want(201).id("examination.id")
	a.put(p.doctor, transferPath(earlier), nil).refused("wrong_state")
	a.put(p.doctor, transferPath(latest), nil).want(204)
}

func TestNoDraftBeforeSomebodyFoundThePatientFit(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	sitting := a.technique("Tập ngồi")
	a.group(care.FitSuitable, sitting)
	path := p.path("/examinations")
	draft := func() response { return a.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(sitting))) }

	a.db.ClinicalRecord.Update().ClearIsOutpatientFit().ExecX(ctx)
	draft().refused("not_outpatient_fit")
	a.post(p.doctor, path, p.examination(M{"outpatient_fitness": fitness(M{"is_fit": false})})).want(201)
	draft().refused("not_outpatient_fit")
	a.post(p.doctor, path, p.examination(suspected)).want(201)
	draft().refused("new_stroke_suspected")

	a.post(p.doctor, path, p.examination(nil)).want(201)
	draft().refused("not_outpatient_fit")
	a.post(p.doctor, path, p.examination(M{"outpatient_fitness": fitness(nil)})).want(201)
	draft().want(201)
}

func TestAFitPatientStaysFitUntilSomethingHappens(t *testing.T) {
	a := newApp(t)
	p, covering := a.treat(), a.doctor()
	path := p.path("/examinations")
	a.db.ClinicalRecord.Update().ClearIsOutpatientFit().ExecX(ctx)
	a.get(p.doctor, path).want(200).is("fitness_in_force", nil)
	a.post(p.doctor, path, p.examination(M{"outpatient_fitness": fitness(nil)})).want(201)

	a.post(p.doctor, path, p.examination(nil)).want(201)
	later := a.post(covering, path, p.examination(M{"visit_id": p.arrived(&covering)})).want(201).id("examination.id")
	a.put(p.doctor, "/api/examinations/"+later.String()+"/clinical-stage", M{"confirmed": true}).want(200)
	a.get(p.doctor, path).want(200).is("examinations.0.outpatient_fitness", nil).
		is("fitness_in_force.is_fit", true).is("fitness_in_force.decided_by.id", p.doctor.id)
	sitting := a.technique("Tập ngồi")
	a.group(care.FitSuitable, sitting)
	a.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(sitting))).want(201)

	a.post(p.doctor, path, p.examination(suspected)).want(201)
	a.get(p.doctor, path).want(200).is("fitness_in_force", nil)
}

func TestNothingResumesDuringAHospitalStay(t *testing.T) {
	p := treatWithNumbers(t)
	version := p.approved(p.technique("Tập ngồi"))
	pause := "/api/roadmap-versions/" + version.String() + "/pause"
	p.put(p.doctor, pause, M{"reason": "Sốt"}).want(200)
	p.put(p.doctor, p.path("/hospital-stay"), nil).want(204)
	p.delete(p.doctor, pause).refused("wrong_state")
	p.get(p.doctor, p.path("/examinations")).want(200).is("fitness_in_force", nil)
}

func TestFindingThePatientUnfitPausesTheRoadmap(t *testing.T) {
	p := treatWithNumbers(t)
	version := p.approved(p.technique("Tập ngồi"))
	unfit := M{"outpatient_fitness": fitness(M{"is_fit": false})}
	p.post(p.doctor, p.path("/examinations"), p.examination(unfit)).want(201)
	p.post(p.doctor, p.path("/examinations"), p.examination(unfit)).want(201)
	p.check(p.db.RoadmapVersion.GetX(ctx, version).PausedAt != nil, "the roadmap still runs")
	p.check(p.hears(p.account, "roadmap.paused") == 1, "the patient should hear of it once")
	p.delete(p.doctor, "/api/roadmap-versions/"+version.String()+"/pause").refused("not_outpatient_fit")

	p.check(p.db.TreatmentEpisode.GetX(ctx, p.episode).Status == treatmentepisode.StatusAdmitted, "the treatment ended")
	slot := p.openSlot(p.doctor, 26*hours)
	p.post(p.doctor, "/api/visits", p.newVisit(at(slot))).want(201)
}

func TestNoIllnessAndNoMedicineIsAnAnswer(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	record := func(change M) response {
		return a.post(p.doctor, p.path("/examinations"), p.examination(M{"outpatient_fitness": fitness(change)}))
	}
	for _, field := range []string{"comorbidities", "current_medicines"} {
		record(M{field: nil}).want(422)
		record(M{field: []string{" "}}).want(422)
		record(M{field: []string{}}).want(201)
	}
}
