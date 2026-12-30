package api_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/internal/platform/rbac"
)

func newScore(barthel int, fim ...int) M {
	body := M{"client_key": uuid.New(), "barthel": barthel}
	if len(fim) > 0 {
		body["fim"] = fim[0]
	}
	return body
}

func (t *treated) wantClosed(order uuid.UUID) {
	t.Helper()
	t.check(t.db.TherapyOrder.GetX(ctx, order).Status == therapyorder.StatusCompleted, "the order still runs")
	scores := t.db.StageAssessment.Query().Where(stageassessment.OrderIDEQ(order)).CountX(ctx)
	t.check(scores == 1, "the order hasn't one score")
	isOpen := t.db.Assignment.Query().Where(assignment.IsAssessmentOnlyEQ(true), assignment.EndedAtIsNil()).ExistX(ctx)
	t.check(!isOpen, "the therapist is still assigned")
}

func TestAnAssessorSeesTheOrderAndTheDiagnosis(t *testing.T) {
	p := newApp(t).treat()
	scorer, order := p.assessor("physical")
	_, foreign := p.assessor("speech")
	shown := p.get(scorer, orderPath(order, "/assessment")).want(200).
		is("assessment.order.id", order).is("assessment.diagnosis.diagnosis", "Nhồi máu não").
		is("assessment.score", nil).is("assessment.may_score", true)
	p.check(!strings.Contains(shown.Body.String(), "findings"), "the assessor reads the whole examination")
	p.get(p.doctor, orderPath(order, "/assessment")).want(200).is("assessment.may_score", true)
	p.get(scorer, orderPath(foreign, "/assessment")).want(403)
	p.get(p.person(headMay...), orderPath(order, "/assessment")).want(200).is("assessment.may_score", false)
	p.check(p.logged("record.viewed") == 1, "looking from outside wasn't logged")
	p.get(p.person(deskMay...), orderPath(order, "/assessment")).want(403)
	p.get(p.account, orderPath(order, "/assessment")).want(403)
}

func TestATherapistScoresAnOrderedAssessment(t *testing.T) {
	p := newApp(t).treat()
	scorer, order := p.assessor("physical")
	url := orderPath(order, "/assessment")
	p.post(scorer, url, newScore(55, 80)).want(201).is("assessment.order.status", "completed").is("assessment.may_score", false).
		is("assessment.score.barthel", 55).is("assessment.score.fim", 80).is("assessment.score.recorded_by.id", scorer.id)
	p.wantClosed(order)
	p.check(p.logged("barthel.recorded") == 1 && p.logged("therapy_order.completed") == 1, "the score wasn't logged")
	p.check(p.hears(p.doctor, "assessment.scored") == 1, "the main doctor wasn't told")

	// Their part is over, and the doctor finds the score with those from examinations.
	p.get(scorer, url).want(403)
	p.get(scorer, p.path("/scores")).want(403)
	p.post(p.doctor, p.path("/examinations"), p.examination(M{"barthel": 60})).want(201)
	p.get(p.doctor, p.path("/scores")).want(200).has("scores", 2).
		is("scores.0.barthel", 60).is("scores.0.order_id", nil).is("scores.1.barthel", 55).is("scores.1.order_id", order)
}

func TestScoringWaitsForTheDoctorsOrder(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	treating := p.therapist("physical")
	p.allow(treating, rbac.TherapySessionsRecord)
	p.assign(treating, "physical")
	therapy := p.order("therapy")
	p.post(treating, orderPath(therapy, "/assessment"), newScore(50)).refused("assessment_not_ordered")

	scorer, order := p.assessor("physical")
	waiting := p.order("assessment")
	p.post(scorer, orderPath(waiting, "/assessment"), newScore(50)).refused("wrong_state")
	p.check(p.logged("access.denied") == 0, "waiting was logged as an attempt")

	stranger := p.therapist("physical")
	p.allow(stranger, rbac.TherapySessionsRecord)
	for _, who := range []person{treating, stranger, p.person(deskMay...), p.account} {
		p.post(who, orderPath(order, "/assessment"), newScore(50)).want(403)
	}
	p.check(p.logged("access.denied") == 4, "an attempt wasn't logged")
	p.check(p.db.StageAssessment.Query().Where(stageassessment.BarthelNotNil()).CountX(ctx) == 0, "a score was stored")

	p.delete(p.doctor, orderPath(order, "")).want(204)
	p.post(p.doctor, orderPath(order, "/assessment"), newScore(50)).refused("wrong_state")
}

func TestScoresOutsideTheScaleAreRefused(t *testing.T) {
	p := newApp(t).treat()
	scorer, order := p.assessor("physical")
	url := orderPath(order, "/assessment")
	for _, body := range []M{newScore(105), newScore(-5), newScore(57), newScore(50, 17), newScore(50, 127), {"client_key": uuid.New(), "fim": 80}} {
		p.post(scorer, url, body).want(422)
	}
	p.post(scorer, url, newScore(0)).want(201).is("assessment.score.barthel", 0).is("assessment.score.fim", nil)
}

func TestTheDoctorScoresWhenNobodyCan(t *testing.T) {
	p := newApp(t).treat()
	waiting := p.order("assessment")
	p.post(p.doctor, orderPath(waiting, "/assessment"), newScore(40)).want(201)
	p.wantClosed(waiting)
	p.check(p.hears(p.doctor, "assessment.scored") == 0, "the doctor was told about their own score")

	scorer, order := p.assessor("physical")
	p.post(p.doctor, orderPath(order, "/assessment"), newScore(40)).want(201)
	p.wantClosed(order)
	p.check(p.hears(scorer, "assessment.ended") == 1, "the therapist still waits for the patient")
}

func TestACoveringDoctorScoresWhileThePatientIsHere(t *testing.T) {
	p := treatWithNumbers(t)
	covering, order := p.app.doctor(), p.order("assessment")
	url := orderPath(order, "/assessment")
	p.post(covering, url, newScore(40)).want(403)
	slot := p.openSlot(p.doctor, hours)
	covered := p.db.Visit.UpdateOneID(p.book(slot)).SetCoveringDoctorID(covering.id).SetStatus("checked_in").SaveX(ctx)
	p.post(covering, url, newScore(40)).want(201).is("assessment.score.recorded_by.id", covering.id)
	p.check(p.hears(p.doctor, "assessment.scored") == 1, "the main doctor wasn't told")
	p.check(p.db.Visit.GetX(ctx, covered.ID).Status == "checked_in", "scoring ended the visit")
}

func TestSendingAScoreAgainAnswersTheSame(t *testing.T) {
	p := newApp(t).treat()
	scorer, order := p.assessor("physical")
	body := newScore(55)
	first := p.post(scorer, orderPath(order, "/assessment"), body).want(201)
	// What the doctor finds after the therapist's part ended is none of their business.
	p.post(p.doctor, p.path("/examinations"), p.examination(M{"diagnosis": "Chẩn đoán mới"})).want(201)
	again := p.post(scorer, orderPath(order, "/assessment"), body).want(201)
	p.check(first.Body.String() == again.Body.String(), "sending it again answered something else")
	again.is("assessment.diagnosis", nil)
	p.wantClosed(order)
	p.check(p.logged("access.denied") == 0, "sending it again was logged as an attempt")
	p.post(scorer, orderPath(p.order("assessment"), "/assessment"), body).refused("client_key_reused")
}

func TestTwoOrdersShareOneAssessor(t *testing.T) {
	p := newApp(t).treat()
	scorer, first := p.assessor("physical")
	second := p.order("assessment")
	p.put(p.person(deskMay...), orderPath(second, "/therapist"), M{"therapist_id": scorer.id}).want(200)
	p.post(scorer, orderPath(first, "/assessment"), newScore(50)).want(201)
	p.post(scorer, orderPath(second, "/assessment"), newScore(50)).want(201)
	p.wantClosed(second)
}

func TestAScoreLeavesTheExaminationAsItWas(t *testing.T) {
	p := newApp(t).treat()
	examination := p.examinedBy(p.app.doctor(), false, "integration", "proposed")
	p.db.StageAssessment.Update().Where(stageassessment.ClinicalRecordIDEQ(examination)).SetNihss(7).ExecX(ctx)
	scorer, order := p.assessor("physical")
	p.post(scorer, orderPath(order, "/assessment"), newScore(50)).want(201)
	p.get(p.doctor, p.path("/examinations")).want(200).
		is("examinations.0.nihss", 7).is("examinations.0.clinical_stage", "integration").is("examinations.0.barthel", nil)
	p.put(p.doctor, "/api/examinations/"+examination.String()+"/clinical-stage", M{"confirmed": true}).want(200)
}

func TestAnOrderedScoreBacksAStageProposal(t *testing.T) {
	p := newApp(t).treat()
	p.set("evidence_max_days", "14")
	physio := p.therapist("physical")
	p.assign(physio, "physical")
	p.post(physio, p.path("/proposals"), newStage("integration")).refused("evidence_too_old")
	scorer, order := p.assessor("physical")
	score := p.post(scorer, orderPath(order, "/assessment"), newScore(70)).want(201).id("assessment.score.id")
	p.post(physio, p.path("/proposals"), newStage("integration")).want(201).is("proposal.evidence_assessment_id", score)
}

func TestAChangedScoreOutdatesADraftAndAWorseOneAsksForAReview(t *testing.T) {
	p := newApp(t).treat()
	p.set("barthel_worsening_points", "10")
	p.approved(p.technique("Tập ngồi"))
	draft := p.draft(p.technique("Tập đứng"))
	scoreAgain := func(barthel int) roadmapversion.Status {
		p.ahead += time.Minute
		scorer, order := p.assessor("physical")
		p.post(scorer, orderPath(order, "/assessment"), newScore(barthel)).want(201)
		return p.db.RoadmapVersion.GetX(ctx, draft).Status
	}
	// The first score, and the same one again, change nothing.
	p.check(scoreAgain(60) == "draft" && scoreAgain(60) == "draft", "the draft expired without a change")
	p.check(scoreAgain(55) == "outdated", "the draft still rests on the old score")
	p.get(p.doctor, p.path("/roadmap-versions")).want(200).is("versions.0.has_newer_examination", nil)
	p.check(p.hears(p.doctor, "roadmap.review_needed") == 0, "the doctor was asked too early")
	scoreAgain(40)
	p.check(p.hears(p.doctor, "roadmap.review_needed") == 1, "the doctor wasn't asked")
}

func TestAScoreWhoseLogEntryFailsIsUndone(t *testing.T) {
	p := newApp(t).treat()
	scorer, order := p.assessor("physical")
	p.breakLog()
	p.post(scorer, orderPath(order, "/assessment"), newScore(50)).want(500)
	p.check(p.db.StageAssessment.Query().Where(stageassessment.BarthelNotNil()).CountX(ctx) == 0, "the score was stored")
	p.check(p.db.TherapyOrder.GetX(ctx, order).Status == therapyorder.StatusAssigned, "the order ended")
	p.check(p.hears(p.doctor, "assessment.scored") == 0, "the doctor was told")
}

func TestNoScoreWhileInHospital(t *testing.T) {
	p := newApp(t).treat()
	scorer, order := p.assessor("physical")
	p.db.TreatmentEpisode.UpdateOneID(p.episode).SetHospitalizedAt(p.clinic.Now()).ExecX(ctx)
	p.get(scorer, orderPath(order, "/assessment")).want(200).is("assessment.may_score", false)
	p.post(scorer, orderPath(order, "/assessment"), newScore(50)).refused("wrong_state")
}

func TestScoringClosesTheSessionsOfTheOrder(t *testing.T) {
	p := treatWithNumbers(t)
	scorer, order := p.assessor("physical")
	now, later := p.openSlotAt(scorer, p.clinic.Now().Truncate(time.Second)), p.openSlot(scorer, 72*hours)
	open, booked := p.session(order, now), p.session(order, later)
	p.put(scorer, sessionPath(open, "/check-in"), nil).want(200)
	p.get(scorer, sessionPath(open, "/work")).want(200).is("session.order_id", order)
	p.put(p.doctor, p.path("/hospital-stay"), nil).refused("wrong_state")

	p.post(scorer, orderPath(order, "/assessment"), newScore(50)).want(201)
	done := p.db.TherapySession.GetX(ctx, open)
	p.check(done.Status == therapysession.StatusRecorded && *done.RecordedBy == scorer.id, "the session stays open")
	p.check(p.db.TherapySession.GetX(ctx, booked).Status == therapysession.StatusCancelled, "the patient comes for nothing")
	p.check(p.hears(p.account, "session.changed") == 1, "the patient wasn't told once")
	p.put(p.doctor, p.path("/hospital-stay"), nil).want(204)
}

func TestScoringAtTheSameTimeStoresOneScore(t *testing.T) {
	p := newApp(t).treat()
	scorer, order := p.assessor("physical")
	url, same := orderPath(order, "/assessment"), newScore(50)
	statuses := make([]int, 4)
	var wg sync.WaitGroup
	for i, body := range []M{same, same, newScore(60)} {
		wg.Go(func() { statuses[i] = p.post(scorer, url, body).Code })
	}
	wg.Go(func() { statuses[3] = p.post(p.doctor, url, newScore(70)).Code })
	wg.Wait()

	p.wantClosed(order)
	// When somebody else was first, both are refused, for whichever reason they meet.
	p.check((statuses[0] == 201) == (statuses[1] == 201), "the same request was both stored and refused")
	p.check(p.logged("assignment.ended") == 1 && p.logged("therapy_order.completed") == 1, "it ended more than once")
	for _, status := range statuses {
		p.check(status == 201 || status == 409 || status == 403, "somebody got an error")
	}
}

func TestCancellingWhileSomebodyScoresEndsTheOrderOnce(t *testing.T) {
	p := newApp(t).treat()
	scorer, order := p.assessor("physical")
	var wg sync.WaitGroup
	wg.Go(func() { p.post(scorer, orderPath(order, "/assessment"), newScore(50)) })
	wg.Go(func() { p.delete(p.doctor, orderPath(order, "")) })
	wg.Wait()
	isScored := p.db.StageAssessment.Query().Where(stageassessment.OrderIDEQ(order)).ExistX(ctx)
	isCompleted := p.db.TherapyOrder.GetX(ctx, order).Status == therapyorder.StatusCompleted
	p.check(isScored == isCompleted && p.logged("assignment.ended") == 1, "the order ended halfway")
}
