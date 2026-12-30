package treatment

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciselock"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/settings"
)

// Recheck checks the roadmap in use against a new examination. Whoever stores one calls it in the same transaction. It
// only ever locks: opening an exercise again takes a new version approved by the main doctor.
func (f *Feature) Recheck(ctx context.Context, db *ent.Client, episodeID uuid.UUID) error {
	cs, err := f.Case(ctx, db, episodeID)
	if err != nil {
		return err
	}
	if err := cs.Lock(ctx, db); err != nil {
		return err
	}
	if err := f.outdateDrafts(ctx, db, cs); err != nil {
		return err
	}
	examination, err := care.LatestExamination(ctx, db, episodeID)
	if err != nil || examination == nil {
		return err
	}
	version, err := care.ApprovedRoadmap(ctx, db, episodeID)
	if err != nil || version == nil {
		return err
	}
	if isEmergency(examination) {
		// A roadmap paused for another reason now also waits for the new examination.
		if err := f.stop(ctx, db, cs, version, "Nghi đột quỵ mới", &examination.ID); err != nil || version.PausedAt != nil {
			return err
		}
		return f.SystemEntry(cs, "roadmap.paused", "roadmap_version", version.ID).Record(ctx, db)
	}
	isFoundUnfit := examination.IsOutpatientFit != nil && !*examination.IsOutpatientFit
	if isFoundUnfit && version.PausedAt == nil {
		if err := f.stop(ctx, db, cs, version, "Chưa đủ điều kiện điều trị ngoại trú", nil); err != nil {
			return err
		}
		if err := f.SystemEntry(cs, "roadmap.paused", "roadmap_version", version.ID).Record(ctx, db); err != nil {
			return err
		}
	}
	if err := f.lockUnfit(ctx, db, cs, version, examination.ID); err != nil {
		return err
	}
	return f.suggestPauseWhenWorse(ctx, db, version)
}

// recheckScore is Recheck for a score that changed without an examination. No exercise depends on it, so none is locked.
func (f *Feature) recheckScore(ctx context.Context, db *ent.Client, cs *care.Case) error {
	if err := f.outdateDrafts(ctx, db, cs); err != nil {
		return err
	}
	version, err := care.ApprovedRoadmap(ctx, db, cs.Episode.ID)
	if err != nil || version == nil {
		return err
	}
	return f.suggestPauseWhenWorse(ctx, db, version)
}

func (f *Feature) outdateDrafts(ctx context.Context, db *ent.Client, cs *care.Case) error {
	drafts, err := db.RoadmapVersion.Query().
		Where(roadmapversion.EpisodeIDEQ(cs.Episode.ID), roadmapversion.StatusEQ(roadmapversion.StatusDraft)).All(ctx)
	if err != nil {
		return err
	}
	for _, draft := range drafts {
		if err := draft.Update().SetStatus(roadmapversion.StatusOutdated).Exec(ctx); err != nil {
			return err
		}
		if err := f.SystemEntry(cs, "roadmap.outdated", "roadmap_version", draft.ID).Record(ctx, db); err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) lockUnfit(ctx context.Context, db *ent.Client, cs *care.Case, version *ent.RoadmapVersion, examinationID uuid.UUID) error {
	fits, err := f.ExerciseFits.For(ctx, db, examinationID)
	if err != nil {
		return err
	}
	items, err := itemsOf(ctx, db, version.ID)
	if err != nil {
		return err
	}
	hasNewLock, lacksData := false, false
	for _, item := range items {
		var reason exerciselock.Reason
		fit := fits[item.TechniqueID].In(item.BodyRegion)
		switch fit.Group {
		case care.FitSuitable:
			continue
		case care.FitLocked:
			reason = exerciselock.ReasonContraindicated
		case care.FitNotYet:
			reason = exerciselock.ReasonNotYet
		case care.FitCaution:
			if isCaution(item) {
				continue
			}
			reason = exerciselock.ReasonCaution
		default:
			lacksData = true
			continue
		}
		isNew, err := f.lockItem(ctx, db, cs, item, reason, fit, examinationID)
		if err != nil {
			return err
		}
		hasNewLock = hasNewLock || isNew
	}
	if hasNewLock {
		err := f.tellTreatingSide(ctx, db, cs, care.Notice{
			Type: "roadmap.exercise_locked", Title: "Lộ trình thay đổi",
			Body: "Có bài tập phải dừng, các bài khác vẫn tập. Mở ứng dụng để xem.",
		})
		if err != nil {
			return err
		}
	}
	if hasNewLock || lacksData {
		return f.askForReview(ctx, db, version, "Hồ sơ khám mới làm đổi nhóm của bài tập")
	}
	return nil
}

// lockItem returns false when the exercise was already locked for this reason.
func (f *Feature) lockItem(
	ctx context.Context, db *ent.Client, cs *care.Case, item *ent.RoadmapItem, reason exerciselock.Reason,
	fit care.ExerciseFit, examinationID uuid.UUID,
) (bool, error) {
	isLocked, err := db.ExerciseLock.Query().
		Where(exerciselock.RoadmapItemIDEQ(item.ID), exerciselock.ReasonEQ(reason), exerciselock.UnlockedAtIsNil()).Exist(ctx)
	if err != nil || isLocked {
		return false, err
	}
	err = db.ExerciseLock.Create().SetPatientID(cs.Patient.ID).SetRoadmapItemID(item.ID).SetReason(reason).
		SetClinicalRecordID(examinationID).SetIsHomeOnly(reason == exerciselock.ReasonCaution).SetLockedAt(f.Now()).Exec(ctx)
	if err != nil {
		return false, err
	}
	details := map[string]any{
		"technique_code": item.Edges.Technique.Code, "body_region": item.BodyRegion, "factor_codes": decisiveFactors(fit),
		"clinical_record_id": examinationID,
	}
	return true, f.SystemEntry(cs, "exercise.locked", "roadmap_item", item.ID).With(details).Record(ctx, db)
}

func decisiveFactors(fit care.ExerciseFit) []string {
	factors := []string{}
	for _, cause := range fit.Causes {
		if cause.Kind == fit.Causes[0].Kind && !slices.Contains(factors, cause.FactorCode) {
			factors = append(factors, cause.FactorCode)
		}
	}
	return factors
}

func (f *Feature) askForReview(ctx context.Context, db *ent.Client, version *ent.RoadmapVersion, reason string) error {
	if err := version.Update().SetNeedsReviewAt(f.Now()).SetReviewReason(reason).Exec(ctx); err != nil {
		return err
	}
	doctor, err := care.MainDoctorID(ctx, db, version.EpisodeID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "roadmap.review_needed", Title: "Cần xem lại lộ trình",
		Body: "Có một lộ trình cần bác sĩ xem lại. Mở ứng dụng để xem.",
	}, doctor)
}

// suggestPauseWhenWorse compares the last two Barthel scores. The doctor decides, and says why.
func (f *Feature) suggestPauseWhenWorse(ctx context.Context, db *ent.Client, version *ent.RoadmapVersion) error {
	threshold, isSet, err := settings.NumberIfSet(ctx, db, "barthel_worsening_points")
	if err != nil || !isSet {
		return err
	}
	scores, err := scoresOf(db, version.EpisodeID).Limit(2).All(ctx)
	if err != nil || len(scores) < 2 || *scores[1].Barthel-*scores[0].Barthel < threshold {
		return err
	}
	return f.askForReview(ctx, db, version, "Điểm giảm so với lần trước, cân nhắc tạm dừng")
}
