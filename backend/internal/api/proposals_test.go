package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalfinding"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
)

func newStage(target string) M {
	return M{"client_key": uuid.New(), "kind": "clinical_stage", "target_stage": target, "reason": "Người bệnh đã tự đứng"}
}

func newChange(changes ...M) M {
	return M{"client_key": uuid.New(), "kind": "roadmap_change", "changes": changes, "reason": "Bài hiện tại quá nhẹ"}
}

// sendRoadmapChange proposes to drop one of two exercises, from a new therapist of the patient.
func (t *treated) sendRoadmapChange() string {
	t.Helper()
	t.scoredWhenExamined()
	sit, stand := t.technique("Tập ngồi"), t.technique("Tập đứng")
	t.approved(sit, stand)
	physio := t.therapist("physical")
	t.assign(physio, "physical")
	return t.post(physio, t.path("/proposals"), newChange(M{"action": "remove", "technique_id": sit})).
		want(201).get("proposal.id").(string)
}

func (t *treated) scoredWhenExamined() {
	t.db.StageAssessment.Update().Where(stageassessment.EpisodeIDEQ(t.episode)).SetBarthel(60).ExecX(ctx)
}

func (t *treated) score() uuid.UUID {
	order := t.db.TherapyOrder.Create().SetEpisodeID(t.episode).SetDoctorID(t.doctor.id).SetKind("assessment").
		SetSkill("physical").SetStatus("completed").SaveX(ctx)
	return t.db.StageAssessment.Create().SetEpisodeID(t.episode).SetOrderID(order.ID).SetBarthel(60).
		SetCreatedBy(t.doctor.id).SaveX(ctx).ID
}

func TestAStageProposalNeedsARecentOrderedScore(t *testing.T) {
	p := newApp(t).treat()
	physio, url := p.therapist("physical"), p.path("/proposals")
	p.post(physio, url, newStage("integration")).want(403)
	p.assign(physio, "physical")
	p.post(physio, url, newStage("integration")).refused("setting_missing")
	p.set("evidence_max_days", "14")
	p.post(physio, url, newStage("integration")).refused("evidence_too_old")
	evidence := p.score()
	p.post(physio, url, newStage("spastic")).want(422)
	p.ahead = 15 * 24 * hours
	p.post(physio, url, newStage("integration")).refused("evidence_too_old")
	p.ahead = 0

	p.post(physio, url, newStage("integration")).want(201).is("proposal.evidence_assessment_id", evidence)
	p.post(physio, url, newStage("flaccid")).refused("proposal_pending")
	p.check(p.hears(p.doctor, "proposal.sent") == 1, "the doctor wasn't told")
}

func TestAcceptingAStageMakesANewExamination(t *testing.T) {
	p := newApp(t).treat()
	p.set("evidence_max_days", "14")
	running := p.approved(p.technique("Tập ngồi"))
	physio := p.therapist("physical")
	p.assign(physio, "physical")
	p.score()
	before := p.db.ClinicalRecord.Query().Where(clinicalrecord.EpisodeIDEQ(p.episode)).OnlyX(ctx)
	examinedOn := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	p.db.ClinicalFinding.Create().SetClinicalRecordID(before.ID).SetFactorCode("co_cung").SetValue("yes").SetExaminedOn(examinedOn).ExecX(ctx)
	sent := p.post(physio, p.path("/proposals"), newStage("integration")).want(201).get("proposal.id").(string)
	url := "/api/proposals/" + sent + "/decision"

	p.put(physio, url, M{"accepted": true}).want(403)
	p.put(p.person(headMay...), url, M{"accepted": true}).want(403)
	// Another stage than the proposed one needs a reason.
	p.put(p.doctor, url, M{"accepted": true, "target_stage": "flaccid"}).want(422)
	id := p.put(p.doctor, url, M{"accepted": true}).want(200).id("examination_id")

	after := p.db.ClinicalRecord.GetX(ctx, id)
	p.check(after.VersionNo == before.VersionNo+1 && after.Diagnosis == before.Diagnosis, "the examination wasn't copied")
	finding := p.db.ClinicalFinding.Query().Where(clinicalfinding.ClinicalRecordIDEQ(id)).OnlyX(ctx)
	p.check(finding.ExaminedOn.Equal(examinedOn), "the finding lost its day")
	stage := p.db.StageAssessment.Query().Where(stageassessment.ClinicalRecordIDEQ(id)).OnlyX(ctx)
	p.check(*stage.ClinicalStage == "integration" && *stage.ClinicalStageStatus == "confirmed", "the stage isn't in force")
	p.check(p.db.RoadmapVersion.GetX(ctx, running).NeedsReviewAt != nil, "nobody was asked to look at the roadmap")
	p.check(p.hears(physio, "examination.stage_changed") == 1 && p.hears(physio, "proposal.decided") == 1, "the therapist wasn't told")
}

func TestAcceptingARoadmapChangeOnlyMakesADraft(t *testing.T) {
	p := newApp(t).treat()
	sit, stand, walk, jump := p.technique("Tập ngồi"), p.technique("Tập đứng"), p.technique("Tập đi"), p.technique("Tập nhảy")
	running := p.approved(sit, stand)
	p.scoredWhenExamined()
	p.group(care.FitNotYet, jump)
	physio, url := p.therapist("physical"), p.path("/proposals")
	p.assign(physio, "physical")

	p.post(physio, url, newChange(M{"action": "add", "technique_id": jump})).refused("exercise_not_allowed")
	p.post(physio, url, newChange(M{"action": "add", "technique_id": sit})).want(422)
	p.post(physio, url, newChange()).want(422)
	sent := p.post(physio, url, newChange(
		M{"action": "remove", "technique_id": sit, "note": nil},
		M{"action": "reduce_dose", "technique_id": stand, "note": "Còn 5 phút"},
		M{"action": "add", "technique_id": walk},
	)).want(201).is("proposal.changes.1.note", "Còn 5 phút").is("proposal.changes.1.name", "Tập đứng").get("proposal.id").(string)
	draft := p.put(p.doctor, "/api/proposals/"+sent+"/decision", M{"accepted": true, "accepted_technique_ids": []uuid.UUID{stand, walk}}).
		want(200).id("draft_id")

	version := p.db.RoadmapVersion.GetX(ctx, draft)
	p.check(version.Status == "draft" && *version.BasedOnVersionID == running, "it isn't a draft of the running version")
	items := p.db.RoadmapItem.Query().Where(roadmapitem.RoadmapVersionIDEQ(draft)).Order(ent.Asc(roadmapitem.FieldPosition)).AllX(ctx)
	p.check(len(items) == 3 && items[0].TechniqueID == sit && items[1].Change == "changed", "the accepted changes aren't in the draft")
	// The doctor writes the dose of the new exercise before approving.
	p.check(items[2].TechniqueID == walk && items[2].Dose == nil, "the new exercise has a dose nobody wrote")
	p.check(p.db.RoadmapVersion.GetX(ctx, running).Status == "approved", "the running version stopped")
}

func TestAProposalForAnEarlierVersionSaysSo(t *testing.T) {
	p := newApp(t).treat()
	url := "/api/proposals/" + p.sendRoadmapChange() + "/decision"
	p.put(p.doctor, url, M{"accepted": false}).want(422)
	p.approved(p.technique("Tập đi"))
	p.put(p.doctor, url, M{"accepted": false, "reason": "Chưa cần đổi"}).want(200).
		is("proposal.status", "rejected").is("proposal.is_for_earlier_version", true)
	p.put(p.doctor, url, M{"accepted": true}).refused("wrong_state")
}

func TestWaitingProposalsRemindTheDoctorThenTheHead(t *testing.T) {
	p := newApp(t).treat()
	p.set("pending_reminder_working_days", "2")
	head := p.person(headMay...)
	p.sendRoadmapChange()
	p.noError(p.treatment().Remind(ctx))
	p.check(p.hears(p.doctor, "proposal.waiting") == 0, "reminded too early")
	p.ahead = 21 * 24 * hours
	p.noError(p.treatment().Remind(ctx))
	p.noError(p.treatment().Remind(ctx))
	p.check(p.hears(p.doctor, "proposal.waiting") == 1 && p.hears(head, "proposal.waiting") == 1, "not reminded once")
}

func TestTheMainDoctorDecidesTheStageACoveringDoctorEntered(t *testing.T) {
	p := newApp(t).treat()
	running := p.approved(p.technique("Tập ngồi"))
	covering := p.app.doctor()
	url := func(id uuid.UUID) string { return "/api/examinations/" + id.String() + "/clinical-stage" }

	first := p.examinedBy(covering, false, "integration", "proposed")
	p.put(covering, url(first), M{"confirmed": true}).want(403)
	p.put(p.doctor, url(first), M{"confirmed": false}).want(422)
	p.put(p.doctor, url(first), M{"confirmed": true}).want(200).is("examination.clinical_stage_status", "confirmed")
	p.check(p.db.RoadmapVersion.GetX(ctx, running).NeedsReviewAt != nil, "nobody was asked to look at the roadmap")
	p.check(p.hears(covering, "examination.stage_decided") == 1, "the covering doctor wasn't told")

	second := p.examinedBy(covering, false, "flaccid", "proposed")
	p.put(p.doctor, url(second), M{"confirmed": false, "reason": "Cơ lực vẫn tốt"}).want(200).
		is("examination.clinical_stage_status", "rejected")
	p.put(p.doctor, url(first), M{"confirmed": true}).refused("wrong_state")
}

func TestTheDraftOfAnAcceptedChangeKeepsTheSources(t *testing.T) {
	p := newApp(t).treat()
	sent := p.sendRoadmapChange()
	kept := p.db.RoadmapItem.Query().Where(roadmapitem.TitleEQ("Tập đứng")).OnlyX(ctx)
	passage, revision := p.passage()
	p.db.RoadmapCitation.Create().SetRoadmapItemID(kept.ID).SetGuidelineChunkID(passage).SetQuote("…").ExecX(ctx)
	draft := p.put(p.doctor, "/api/proposals/"+sent+"/decision", M{"accepted": true}).want(200).id("draft_id")
	revision.Update().SetStatus("archived").ExecX(ctx)
	p.approve(draft).refused("source_inactive")
}

func TestAStageThatWaitsForTheMainDoctorChangesNothingYet(t *testing.T) {
	p := newApp(t).treat()
	p.set("evidence_max_days", "14")
	p.score()
	physio, sit := p.therapist("physical"), p.technique("Tập ngồi")
	p.assign(physio, "physical")
	p.ahead = time.Minute
	p.examinedBy(p.app.doctor(), false, "integration", "proposed")
	p.post(physio, p.path("/proposals"), newStage("spastic")).want(422)
	p.group(care.FitSuitable, sit)
	p.approve(p.draft(sit)).want(200)
}

func TestNothingIsDecidedDuringAHospitalStay(t *testing.T) {
	p := newApp(t).treat()
	sit, stand := p.technique("Tập ngồi"), p.technique("Tập đứng")
	p.approved(sit, stand)
	physio := p.therapist("physical")
	p.assign(physio, "physical")
	p.db.TreatmentEpisode.UpdateOneID(p.episode).SetHospitalizedAt(p.clinic.Now()).ExecX(ctx)
	p.approve(p.draft(sit)).refused("wrong_state")
	p.post(physio, p.path("/proposals"), newChange(M{"action": "remove", "technique_id": sit})).refused("wrong_state")
}

func TestFieldsThatDoNotApplyMayBeNull(t *testing.T) {
	p := newApp(t).treat()
	sent := p.sendRoadmapChange()
	version := p.db.RoadmapVersion.Query().OnlyX(ctx).ID
	p.put(p.doctor, "/api/proposals/"+sent+"/decision", M{"accepted": true, "reason": nil, "target_stage": nil, "accepted_technique_ids": nil}).want(200)
	file := uuid.New()
	p.fakes.UsableFiles = []uuid.UUID{file}
	p.consent(p.doctor, version, M{
		"client_key": uuid.New(), "explained_by_id": p.doctor.id, "decision": "agreed", "method": "paper", "otp": nil,
		"evidence_file_id": file, "decided_by_id": nil, "reason": nil,
	}).want(201)
	p.post(p.doctor, p.path("/therapy-orders"), M{
		"client_key": uuid.New(), "kind": "therapy", "skill": "physical", "session_count": nil, "preferred_therapist_id": nil,
	}).want(201)
	p.set("follow_up_tolerance_days", "3")
	p.post(p.doctor, "/api/visits", p.newVisit(M{"planned_week": p.dayIn(40), "shift_id": nil, "starts_at": nil})).want(201)
	p.post(p.doctor, "/api/visits", p.newVisit(M{"planned_week": nil, "shift_id": uuid.New(), "starts_at": p.clinic.Now().Add(hours)})).refused("shift_not_confirmed")
}

// A head who is also the main doctor hears once.
func TestAReminderReachesNobodyTwice(t *testing.T) {
	a := newApp(t)
	p := a.treatBy(a.doctor(headMay...))
	p.set("pending_reminder_working_days", "2")
	p.draft(p.technique("Tập ngồi"))
	p.ahead = 120 * hours
	p.noError(p.treatment().Remind(ctx))
	p.check(p.hears(p.doctor, "roadmap.draft_waiting") == 1, "the doctor wasn't told once")
}

func TestAConsentNeedsAMainDoctor(t *testing.T) {
	p := newApp(t).treat()
	version := p.approved(p.technique("Tập ngồi"))
	p.fakes.SigningCodes = map[uuid.UUID]string{p.patient.ID: "123456"}
	p.db.Assignment.Update().SetEndedAt(p.clinic.Now()).ExecX(ctx)
	body := byCode(p, "agreed")
	body["explained_by_id"] = 0
	p.consent(p.person(deskMay...), version, body).want(422)
}

func TestTheMainDoctorSeesWhatWaitsForThem(t *testing.T) {
	p := newApp(t).treat()
	const url = "/api/me/waiting-decisions"
	covering := p.app.doctor()
	draft := p.draft(p.technique("Tập ngồi"))
	p.examinedBy(covering, false, "flaccid", "proposed")
	latest := p.examinedBy(covering, false, "integration", "proposed")

	p.get(p.doctor, url).want(200).has("roadmap_drafts", 1).is("roadmap_drafts.0.id", draft).
		has("clinical_stages", 1).is("clinical_stages.0.examination_id", latest).is("clinical_stages.0.proposed_by.id", covering.id)
	p.get(covering, url).want(200).has("roadmap_drafts", 0).has("clinical_stages", 0)
	p.get(p.therapist("physical"), url).want(403)

	p.decide(p.doctor, draft, M{"approved": false, "reason": "Chưa phù hợp"}).want(200)
	p.put(p.doctor, "/api/examinations/"+latest.String()+"/clinical-stage", M{"confirmed": true}).want(200)
	p.get(p.doctor, url).want(200).has("roadmap_drafts", 0).has("clinical_stages", 0)
}
