package api_test

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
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

const paperFiles = "/api/discharge-paper-files"

func withPaper(file uuid.UUID, change M) M {
	paper := M{"discharge_paper_issuer": "Bệnh viện A", "discharge_paper_date": "2020-01-31", "discharge_paper_file_id": file}
	maps.Copy(paper, change)
	return M{"outpatient_fitness": fitness(paper)}
}

func TestADischargePaperIsAFileOfItsOwn(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	a.attach(p.account, paperFiles, "%PDF-1.7 paper").want(403)
	a.attach(p.doctor, paperFiles, "just words").want(422)
	a.attach(p.doctor, paperFiles, "%PDF-"+strings.Repeat("x", 10<<20)).want(413)

	file := a.attach(p.doctor, paperFiles, "%PDF-1.7 paper").want(201).id("file_id")
	other := a.treat()
	record := func(who *treated, change M) response {
		return a.post(who.doctor, who.path("/examinations"), who.examination(change))
	}
	record(other, withPaper(file, nil)).want(422)
	record(p, withPaper(file, M{"discharge_paper_issuer": ""})).want(422)
	consent := a.uploadConsent(p.doctor, "%PDF-1.7 signed").want(201).id("file_id")
	record(p, withPaper(consent, nil)).want(422)

	first := record(p, withPaper(file, nil)).want(201).is("examination.outpatient_fitness.discharge_paper_file_id", file).id("examination.id")
	record(p, withPaper(file, nil)).want(201)
	sameDoctor := a.treatBy(p.doctor)
	record(sameDoctor, withPaper(file, nil)).want(422)

	path := "/api/examinations/" + first.String() + "/discharge-paper"
	shown := a.get(p.doctor, path).want(200)
	isPrivate := shown.Header().Get("Cache-Control") == "private, no-store"
	a.check(shown.Body.String() == "%PDF-1.7 paper" && isPrivate, "the paper isn't what the doctor attached")
	physio := a.therapist("physical")
	p.assign(physio, "physical")
	for _, who := range []person{physio, a.doctor(), p.account} {
		a.get(who, path).want(403)
	}
	views := a.logged("record.viewed")
	a.get(a.person(headMay...), path).want(200)
	a.check(a.logged("record.viewed") == views+1, "nobody knows that the head looked at it")

	without := record(p, M{"outpatient_fitness": fitness(nil)}).want(201).id("examination.id")
	a.get(p.doctor, "/api/examinations/"+without.String()+"/discharge-paper").want(404)
}

func TestTheClinicMayInsistOnThePhotoOfTheDischargePaper(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	a.set("discharge_paper_required", "true")
	file := uuid.New()
	a.fakes.UsableFiles = []uuid.UUID{file}
	record := func(change M) response { return a.post(p.doctor, p.path("/examinations"), p.examination(change)) }

	noPhoto := withPaper(file, nil)
	delete(noPhoto["outpatient_fitness"].(M), "discharge_paper_file_id")
	record(noPhoto).want(422)
	record(withPaper(file, nil)).want(201)
	record(M{"outpatient_fitness": fitness(M{"is_fit": false})}).want(201)
}

func TestAnEmergencyDoesntWaitForTheLog(t *testing.T) {
	a := newApp(t)
	p, covering := a.treat(), a.doctor()
	reader := a.person(rbac.AuditLogsView)
	version := p.approved(a.technique("Tập ngồi"))
	path := p.path("/examinations")
	a.breakLog()

	a.post(p.doctor, path, p.examination(nil)).want(500)
	body := p.examination(M{
		"is_new_stroke_suspected": true, "visit_id": p.arrived(&covering), "clinical_stage": "integration",
		"time_stage_override": "chronic", "time_stage_reason": "Có đợt trước", "barthel": 40,
	})
	a.post(covering, path, body).want(201).is("examination.is_emergency", true)
	a.check(a.db.RoadmapVersion.GetX(ctx, version).PausedAt != nil, "the roadmap still runs")
	a.check(a.hears(p.doctor, "examination.emergency") == 1, "the main doctor wasn't told")
	a.delete(p.doctor, "/api/roadmap-versions/"+version.String()+"/pause").want(409)

	happenedAt := a.clinic.Now()
	for range 2 {
		p.ahead += time.Minute
		a.check(a.clinic.WritePendingLog(ctx) != nil, "the log can't work yet")
	}
	a.check(a.hears(reader, "audit_log.down") == 1, "whoever reads the log should be told once")

	_, err := a.sql.ExecContext(ctx, "ALTER TABLE access_logs DROP CONSTRAINT log_is_down")
	a.noError(err)
	p.ahead += time.Hour
	a.noError(a.clinic.WritePendingLog(ctx))
	a.noError(a.clinic.WritePendingLog(ctx))
	for _, action := range []string{
		"visit.completed", "examination.recorded", "examination.emergency_found", "barthel.recorded", "stage.proposed",
		"time_stage.proposed", "roadmap.paused",
	} {
		entry := a.db.AccessLog.Query().Where(accesslog.ActionEQ(action)).OnlyX(ctx)
		a.check(!entry.OccurredAt.After(happenedAt), action+" lost the moment it happened")
	}
	a.check(a.db.PendingLogEntry.Query().CountX(ctx) == 0, "something still waits")
	a.check(a.hears(reader, "audit_log.down") == 1, "they were told again although the log works")
}
