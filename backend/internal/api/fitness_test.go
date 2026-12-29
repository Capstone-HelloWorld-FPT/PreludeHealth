package api_test

import (
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/therapysession"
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
