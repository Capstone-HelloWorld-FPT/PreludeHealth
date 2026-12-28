package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/features/treatment"
	"preludehealth/backend/internal/platform/care"
)

func (a *app) treatment() *treatment.Feature { return &treatment.Feature{Clinic: a.clinic} }

// recheck is what storing an examination does.
func (t *treated) recheck() {
	t.Helper()
	t.noError(t.clinic.InTx(ctx, func(db *ent.Client) error { return t.treatment().Recheck(context.Background(), db, t.episode) }))
}

func TestTheMainDoctorApprovesAndThePatientSeesOnlyThatVersion(t *testing.T) {
	p := newApp(t).treat()
	sit, stand := p.technique("Tập ngồi"), p.technique("Tập đứng")
	first := p.approved(sit)
	p.group(care.FitSuitable, stand)
	draft := p.draft(sit, stand)

	p.get(p.account, p.path("/roadmap")).want(200).is("roadmap.id", first).is("is_treatment_agreed", false)
	p.get(p.doctor, "/api/roadmap-versions/"+draft.String()).want(200).is("changes_from_current.added.0", "Tập đứng")
	// put repeats the approval, which must log and tell nothing twice.
	p.approve(draft).want(200).is("roadmap.approved_by.id", p.doctor.id)
	p.get(p.account, p.path("/roadmap")).want(200).is("roadmap.id", draft)
	p.check(p.db.RoadmapVersion.GetX(ctx, first).Status == roadmapversion.StatusArchived, "the old version is still in use")
	p.approve(first).refused("wrong_state")
}

func TestApprovalAsksForWhatOnlyADoctorCanWrite(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	draft := p.draft(sit)
	p.approve(draft).refused("missing_data")
	for group, code := range map[care.FitGroup]string{
		care.FitMissingData: "missing_data", care.FitNotYet: "exercise_not_allowed",
		care.FitLocked: "exercise_not_allowed", care.FitCaution: "safety_note_missing",
	} {
		p.group(group, sit)
		p.approve(draft).refused(code)
	}

	p.group(care.FitSuitable, sit)
	p.item(draft, sit).Update().SetDose("  ").ExecX(ctx)
	p.approve(draft).refused("dose_missing")
	p.item(draft, sit).Update().SetDose("10 phút").SetIsHome(true).SetHomeDays([]int{1, 3}).ExecX(ctx)
	p.approve(draft).refused("home_plan_missing")
	p.item(draft, sit).Update().SetHomeTimesPerDay(2).ExecX(ctx)
	p.approve(draft).want(200).is("roadmap.items.0.home_days.1", 3)
}

func TestACautiousExerciseGoesHomeOnlyWhenTheClinicAllowsIt(t *testing.T) {
	p := newApp(t).treat()
	stairs := p.technique("Lên cầu thang")
	p.group(care.FitCaution, stairs)
	draft := p.draft(stairs)
	p.item(draft, stairs).Update().SetSafetyNote("Có người đỡ").SetIsHome(true).SetHomeDays([]int{2}).SetHomeTimesPerDay(1).ExecX(ctx)

	p.approve(draft).refused("caution_not_allowed_at_home")
	p.set("caution_exercises_at_home", "true")
	p.approve(draft).refused("safety_note_missing")
	p.item(draft, stairs).Update().SetHomeSupport("Con gái đứng cạnh").SetHomeStopWhen("Khi mệt").ExecX(ctx)
	// No choice of the clinic opens an exercise the patient mustn't do.
	p.group(care.FitLocked, stairs)
	p.approve(draft).refused("exercise_not_allowed")
	p.group(care.FitCaution, stairs)
	p.approve(draft).want(200).is("roadmap.items.0.is_home", true).is("roadmap.items.0.group", "caution")

	p.set("caution_exercises_at_home", "false")
	p.get(p.account, p.path("/roadmap")).want(200).is("roadmap.items.0.is_home", false)
}

func TestASourceNoLongerInUseOutdatesTheDraft(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	passage, revision := p.passage()
	cite := func(version uuid.UUID) {
		p.db.RoadmapCitation.Create().SetRoadmapItemID(p.item(version, sit).ID).SetGuidelineChunkID(passage).SetQuote("…").ExecX(ctx)
	}
	p.group(care.FitSuitable, sit)
	draft := p.draft(sit)
	cite(draft)
	p.approve(draft).want(200).is("roadmap.items.0.citations.0.document_number", "3109/QĐ-BYT")

	// Another decree that replaces this one takes over on the day it comes into force.
	document := revision.QueryGuideline().OnlyX(ctx)
	replacement := p.db.Guideline.Create().SetDocumentNumber("1234/QĐ-BYT").SetTitle("Mới").SetKind("procedure").
		SetIssuedOn(p.clinic.Today()).SetIssuedYear(2026).SetEffectiveOn(p.clinic.Today().AddDate(0, 0, 2)).SaveX(ctx)
	p.db.GuidelineRelation.Create().SetGuidelineID(replacement.ID).SetTargetID(document.ID).SetKind("replaces").ExecX(ctx)
	second := p.draft(sit)
	cite(second)
	p.approve(second).want(200)
	p.ahead = 3 * 24 * hours
	third := p.draft(sit)
	cite(third)
	p.approve(third).refused("source_inactive")
	p.approve(third).refused("draft_outdated")

	p.approved(sit)
	p.db.Technique.UpdateOneID(sit).SetIsActive(false).ExecX(ctx)
	p.approve(p.draft(sit)).refused("source_inactive")
}

func TestOthersNeverDecideOrSeeADraft(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	running, draft := p.approved(sit), p.draft(sit)
	head, caregiver := p.person(headMay...), p.person()
	p.fakes.CaregiverGroups = map[care.Group][]int64{care.ScheduleGroup: {caregiver.id}}

	for _, who := range []person{head, p.account, caregiver, p.app.doctor()} {
		p.decide(who, draft, M{"approved": true}).want(403)
		p.get(who, "/api/roadmap-versions/"+draft.String()).want(403)
	}
	denied := p.db.AccessLog.Query().Where(accesslog.ActionEQ("access.denied"), accesslog.PatientIDEQ(p.patient.ID)).CountX(ctx)
	p.check(denied == 8, "not every refusal was logged")

	p.get(head, p.path("/roadmap-versions")).want(200).has("versions", 1).is("versions.0.id", running)
	p.check(p.logged("record.viewed") == 1, "the head's view wasn't logged")
	p.get(p.doctor, p.path("/roadmap-versions")).want(200).has("versions", 2)
	p.check(p.logged("record.viewed") == 1, "the main doctor's own view was logged")

	p.get(caregiver, p.path("/roadmap")).want(403)
	p.fakes.CaregiverGroups = map[care.Group][]int64{care.RoadmapGroup: {caregiver.id}}
	p.get(caregiver, p.path("/roadmap")).want(200)
}

func TestRejectingADraftNeedsAReasonAndKeepsTheRunningVersion(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	running, draft := p.approved(sit), p.draft(sit)
	p.decide(p.doctor, draft, M{"approved": false}).want(422)
	p.decide(p.doctor, draft, M{"approved": false, "reason": "Chưa hợp mục tiêu"}).want(200).is("roadmap.status", "rejected")
	p.check(p.db.RoadmapVersion.GetX(ctx, running).Status == roadmapversion.StatusApproved, "the running version stopped")
}

func TestADraftThatWaitsTooLongIsRemindedTwice(t *testing.T) {
	p := newApp(t).treat()
	head := p.person(headMay...)
	// From a Monday, so the days until Friday all count.
	monday := time.Duration((8-int(p.clinic.Today().Weekday()))%7) * 24 * hours
	p.ahead = monday
	p.draft(p.technique("Tập ngồi"))
	p.set("pending_reminder_working_days", "2")
	for _, step := range []struct {
		after        time.Duration
		doctor, head int
	}{{48 * hours, 0, 0}, {72 * hours, 1, 0}, {120 * hours, 2, 1}, {336 * hours, 2, 1}} {
		p.ahead = monday + step.after
		p.noError(p.treatment().Remind(ctx))
		p.noError(p.treatment().Remind(ctx))
		if d, h := len(p.told(p.doctor)), len(p.told(head)); d != step.doctor || h != step.head {
			t.Fatalf("after %s: doctor heard %d times, head %d", step.after, d, h)
		}
	}
}

func TestAnExerciseThatBecameUnfitStaysLockedUntilANewVersion(t *testing.T) {
	p := newApp(t).treat()
	physio := p.therapist("physical")
	p.assign(physio, "physical")
	sit, stand, walk := p.technique("Tập ngồi"), p.technique("Tập đứng"), p.technique("Tập đi")
	running, oldDraft := p.approved(sit, stand, walk), p.draft(sit)

	p.examine(false)
	p.group(care.FitLocked, stand)
	p.group(care.FitNotYet, walk)
	p.recheck()
	p.recheck()
	p.check(p.db.ExerciseLock.Query().CountX(ctx) == 2 && p.logged("exercise.locked") == 2, "the exercises weren't locked once each")
	for _, who := range []person{p.doctor, physio, p.account} {
		p.check(p.hears(who, "roadmap.exercise_locked") == 1, "somebody wasn't told once")
	}
	p.check(p.db.RoadmapVersion.GetX(ctx, oldDraft).Status == roadmapversion.StatusOutdated, "the draft is still open")

	// The same rules calling them suitable again isn't enough: a doctor has to approve a new version.
	p.group(care.FitSuitable, stand, walk)
	p.recheck()
	seen := p.get(p.account, p.path("/roadmap")).want(200)
	seen.is("roadmap.items.0.is_locked", false).is("roadmap.items.1.is_locked", true).is("roadmap.items.2.is_locked", true)
	p.check(seen.get("roadmap.needs_review_at") != nil, "nobody was asked to look again")
	p.put(p.doctor, "/api/roadmap-versions/"+running.String()+"/review", M{"reason": "Các bài khác vẫn hợp"}).
		want(200).is("roadmap.needs_review_at", nil)
	p.approve(p.draft(sit, stand)).want(200).is("roadmap.items.1.is_locked", false)
}

func TestAnExerciseThatNowNeedsCautionStopsOnlyAtHome(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	p.group(care.FitSuitable, sit)
	draft := p.draft(sit)
	p.item(draft, sit).Update().SetIsHome(true).SetHomeDays([]int{1}).SetHomeTimesPerDay(1).ExecX(ctx)
	p.approve(draft).want(200)
	p.set("caution_exercises_at_home", "true")

	p.group(care.FitCaution, sit)
	p.recheck()
	p.get(p.account, p.path("/roadmap")).want(200).is("roadmap.items.0.is_home", false).is("roadmap.items.0.is_locked", false)
}

func TestALockFromAnAlertSurvivesANewVersion(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	running := p.approved(sit)
	p.db.ExerciseLock.Create().SetPatientID(p.patient.ID).SetRoadmapItemID(p.item(running, sit).ID).SetReason("alert").
		SetIsHomeOnly(false).SetLockedAt(p.clinic.Now()).ExecX(ctx)
	p.approve(p.draft(sit)).want(200).is("roadmap.items.0.is_locked", true)
}

func TestASuspectedNewStrokePausesUntilTheMainDoctorExaminesAgain(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	pause := "/api/roadmap-versions/" + p.approved(sit).String() + "/pause"
	p.examine(true)
	p.recheck()
	p.check(p.get(p.account, p.path("/roadmap")).want(200).get("roadmap.paused_at") != nil, "the roadmap still runs")
	p.check(p.hears(p.account, "roadmap.paused") == 1, "the patient wasn't told")
	p.delete(p.doctor, pause).refused("new_stroke_suspected")
	p.approve(p.draft(sit)).refused("new_stroke_suspected")

	p.examinedBy(p.app.doctor(), false, "spastic", "confirmed")
	p.delete(p.doctor, pause).refused("not_outpatient_fit")
	p.examine(false)
	p.delete(p.doctor, pause).want(200).is("roadmap.paused_at", nil)
	p.delete(p.doctor, pause).want(200)
	p.check(p.logged("roadmap.resumed") == 1, "resuming twice was logged twice")
}

func TestAWorseScoreOnlySuggestsAPause(t *testing.T) {
	p := newApp(t).treat()
	pause := "/api/roadmap-versions/" + p.approved(p.technique("Tập ngồi")).String() + "/pause"
	for i, score := range []int{60, 40} {
		p.db.StageAssessment.Create().SetEpisodeID(p.episode).SetBarthel(score).SetCreatedBy(p.doctor.id).
			SetRecordedAt(p.clinic.Now().Add(time.Duration(i) * time.Minute)).ExecX(ctx)
	}
	// Without the clinic's number there's nothing to compare with.
	p.recheck()
	p.check(p.hears(p.doctor, "roadmap.review_needed") == 0, "the doctor was asked without a threshold")
	p.set("barthel_worsening_points", "10")
	p.recheck()
	p.check(p.hears(p.doctor, "roadmap.review_needed") == 1, "the doctor wasn't asked")
	p.get(p.account, p.path("/roadmap")).want(200).is("roadmap.paused_at", nil)

	p.put(p.doctor, pause, M{"reason": " "}).want(422)
	p.put(p.account, pause, M{"reason": "Điểm giảm"}).want(403)
	p.put(p.doctor, pause, M{"reason": "Điểm giảm"}).want(200).is("roadmap.pause_reason", "Điểm giảm")
}

func byCode(p *treated, decision string) M {
	return M{"client_key": uuid.New(), "explained_by_id": p.doctor.id, "decision": decision, "method": "otp", "otp": "123456"}
}

func (t *treated) consent(who person, version uuid.UUID, body M) response {
	t.Helper()
	return t.post(who, "/api/roadmap-versions/"+version.String()+"/treatment-consents", body)
}

func (t *treated) wantAgreed(agreed bool) {
	t.Helper()
	t.get(t.account, t.path("/roadmap")).want(200).is("is_treatment_agreed", agreed)
}

func TestTheLatestTreatmentConsentCounts(t *testing.T) {
	p := newApp(t).treat()
	desk := p.person(deskMay...)
	p.fakes.SigningCodes = map[uuid.UUID]string{p.patient.ID: "123456"}
	version := p.approved(p.technique("Tập ngồi"))
	for i, decision := range []string{"refused", "agreed", "withdrawn"} {
		p.ahead = time.Duration(i) * time.Minute
		body := byCode(p, decision)
		first := p.consent(desk, version, body).want(201).
			is("treatment_consent.decided_by_kind", "patient").is("treatment_consent.decided_by_name", "An Trần")
		p.check(p.consent(desk, version, body).want(201).Body.String() == first.Body.String(), "sending it again answered differently")
		p.wantAgreed(decision == "agreed")
	}
	p.check(p.logged("treatment_consent.recorded") == 3, "sending it again was logged")
}

func TestANewVersionAsksAgainOnlyWhenItAddsATechniqueOrARisk(t *testing.T) {
	p := newApp(t).treat()
	sit, stand := p.technique("Tập ngồi"), p.technique("Tập đứng")
	p.fakes.SigningCodes = map[uuid.UUID]string{p.patient.ID: "123456"}
	agree := func(version uuid.UUID) {
		p.ahead += time.Minute
		p.consent(p.doctor, version, byCode(p, "agreed")).want(201)
		p.wantAgreed(true)
	}
	agree(p.approved(sit, stand))
	p.approved(sit)
	p.wantAgreed(true)
	more := p.approved(sit, stand)
	p.wantAgreed(false)
	agree(more)

	p.group(care.FitCaution, stand)
	riskier := p.draft(sit, stand)
	p.item(riskier, stand).Update().SetSafetyNote("Có người đỡ").ExecX(ctx)
	p.approve(riskier).want(200)
	p.wantAgreed(false)
	agree(riskier)

	atHome := p.draft(sit)
	p.item(atHome, sit).Update().SetIsHome(true).SetHomeDays([]int{1}).SetHomeTimesPerDay(1).ExecX(ctx)
	p.approve(atHome).want(200)
	p.wantAgreed(false)
}

func TestATreatmentConsentNeedsAnApprovedRoadmapTheMainDoctorAndASignature(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	draft := p.draft(sit)
	p.consent(p.doctor, draft, byCode(p, "agreed")).refused("roadmap_not_approved")
	p.group(care.FitSuitable, sit)
	p.approve(draft).want(200)

	p.consent(p.doctor, draft, byCode(p, "agreed")).want(422)
	paper := byCode(p, "agreed")
	paper["method"] = "paper"
	p.consent(p.doctor, draft, paper).want(422)
	file := uuid.New()
	p.fakes.UsableFiles = []uuid.UUID{file}
	paper["evidence_file_id"], paper["explained_by_id"] = file, p.app.doctor().id
	p.consent(p.doctor, draft, paper).want(422)
	p.consent(p.account, draft, byCode(p, "agreed")).want(403)
	p.check(p.db.TreatmentConsent.Query().CountX(ctx) == 0, "a refused consent was stored")
	paper["explained_by_id"] = p.doctor.id
	p.consent(p.doctor, draft, paper).want(201)
}

func TestWhoeverDecidesForThePatientIsStoredByName(t *testing.T) {
	p := newApp(t).treat()
	version := p.approved(p.technique("Tập ngồi"))
	p.fakes.SigningCodes = map[uuid.UUID]string{p.patient.ID: "123456"}
	representative := p.db.Representative.Create().SetPatientID(p.patient.ID).SetFullName("Trần Chi").SaveX(ctx)
	head := p.person(headMay...)
	for kind, name := range map[care.DecisionMakerKind]string{
		care.RepresentativeDecides: "Trần Chi", care.TemporarySignerDecides: "Trần Bình", care.ClinicDecides: "An Nguyen",
	} {
		p.fakes.DecisionMaker = care.DecisionMaker{Kind: kind, RepresentativeID: representative.ID}
		body := byCode(p, "agreed")
		if kind == care.ClinicDecides {
			// Only somebody who holds the permission may be named.
			body["decided_by_id"] = p.doctor.id
			p.consent(p.doctor, version, body).want(422)
			body["decided_by_id"] = head.id
		}
		p.consent(p.doctor, version, body).want(201).
			is("treatment_consent.decided_by_kind", string(kind)).is("treatment_consent.decided_by_name", name)
	}
}
