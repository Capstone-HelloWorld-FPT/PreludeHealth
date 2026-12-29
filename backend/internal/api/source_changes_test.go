package api_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelinerelation"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/features/treatment"
)

type citing struct {
	*treated
	revision  *ent.GuidelineRevision
	passageID int64
	approval  uuid.UUID
	draftID   uuid.UUID
}

func newCiting(a *app) citing {
	a.Helper()
	patient := a.treat()
	passageID, revision := a.passage()
	technique := a.technique("Tập ngồi")
	cite := func(version uuid.UUID) {
		a.db.RoadmapCitation.Create().SetRoadmapItemID(patient.item(version, technique).ID).
			SetGuidelineChunkID(passageID).SetQuote("Tập ngồi").ExecX(ctx)
	}
	a.group("suitable", technique)

	approval := patient.draft(technique)
	cite(approval)
	a.db.RoadmapItem.Update().SetIsHome(true).SetHomeDays([]int{1, 2, 3, 4, 5, 6, 7}).SetHomeTimesPerDay(1).
		SetHomeSupport("Có người đỡ").SetHomeStopWhen("Thấy đau").ExecX(ctx)
	patient.approve(approval).want(200)
	a.fakes.SigningCodes = map[uuid.UUID]string{patient.patient.ID: "123456"}
	patient.consent(patient.doctor, approval, byCode(patient, "agreed")).want(201)

	draftID := patient.draft(technique)
	cite(draftID)
	return citing{patient, revision, passageID, approval, draftID}
}

func (c citing) version(id uuid.UUID) *ent.RoadmapVersion {
	return c.db.RoadmapVersion.GetX(ctx, id)
}

func (c citing) archive() {
	c.Helper()
	library := c.with("guidelines.*")
	c.send("DELETE", "/api/guideline-revisions/"+itoa(c.revision.ID)+"/publication", library, nil).want(204)
}

func (c citing) checkSources() {
	c.Helper()
	c.noError((&treatment.Feature{Clinic: c.clinic}).UpdateSources(context.Background()))
}

func TestArchivingAGuidelineOutdatesDraftsAndMarksTheRunningRoadmap(t *testing.T) {
	c := newCiting(newApp(t))

	c.archive()

	c.check(c.version(c.draftID).Status == roadmapversion.StatusOutdated, "the draft can still be approved")
	running := c.version(c.approval)
	c.check(running.Status == roadmapversion.StatusApproved && running.NeedsReviewAt != nil, "no review was asked for")
	c.check(running.PausedAt == nil, "the training was paused")
	c.get(c.account, "/api/me/exercises").want(200).is("state", "active")
	c.check(c.hears(c.doctor, "roadmap.outdated") == 1, "the main doctor was not told about the draft")
	c.check(c.hears(c.doctor, "roadmap.review_needed") == 1, "the main doctor was not told about the roadmap")
	c.check(c.logged("roadmap.outdated") == 1, "the outdating was not logged")
	shown := c.get(c.doctor, "/api/roadmap-versions/"+c.draftID.String()).want(200).Body.String()
	c.check(strings.Contains(shown, `"is_in_force":false`), "the lost source is not shown")
}

func TestASourceChangeIsToldOnlyOnce(t *testing.T) {
	c := newCiting(newApp(t))
	c.archive()
	c.put(c.doctor, "/api/roadmap-versions/"+c.approval.String()+"/review", M{"reason": "Vẫn phù hợp"}).want(200)

	c.checkSources()
	c.checkSources()

	c.check(c.hears(c.doctor, "roadmap.review_needed") == 1, "the doctor was reminded again")
	c.check(c.hears(c.doctor, "roadmap.outdated") == 1, "the doctor was told twice about the draft")
	c.check(c.version(c.approval).NeedsReviewAt == nil, "the reviewed roadmap was marked again")
}

func TestAReplacementOnlyCountsFromTheDayItTakesEffect(t *testing.T) {
	c := newCiting(newApp(t))
	later := c.clinic.Today().AddDate(0, 0, 2)
	replacement := c.db.Guideline.Create().SetDocumentNumber("55/QĐ-BYT").SetTitle("Bản thay thế").SetKind("procedure").
		SetIssuedOn(c.clinic.Today()).SetIssuedYear(c.clinic.Today().Year()).SetEffectiveOn(later).SaveX(ctx)
	c.db.GuidelineRelation.Create().SetGuidelineID(replacement.ID).SetTargetID(c.revision.GuidelineID).
		SetKind(guidelinerelation.KindReplaces).ExecX(ctx)

	c.checkSources()
	c.check(c.version(c.draftID).Status == roadmapversion.StatusDraft, "the draft was outdated too early")

	c.ahead += 48 * time.Hour
	c.checkSources()
	c.check(c.version(c.draftID).Status == roadmapversion.StatusOutdated, "the draft is still usable")
}

func TestAFailedUpdateLeavesTheArchivingAndIsRetried(t *testing.T) {
	c := newCiting(newApp(t))
	_, err := c.sql.ExecContext(ctx, "ALTER TABLE roadmap_versions ADD CONSTRAINT stuck CHECK (status <> 'outdated') NOT VALID")
	c.noError(err)

	c.archive()
	c.check(c.version(c.draftID).Status == roadmapversion.StatusDraft, "the update did not fail")

	_, err = c.sql.ExecContext(ctx, "ALTER TABLE roadmap_versions DROP CONSTRAINT stuck")
	c.noError(err)
	c.checkSources()
	c.check(c.version(c.draftID).Status == roadmapversion.StatusOutdated, "the retry did not outdate the draft")
}
