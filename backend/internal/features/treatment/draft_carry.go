package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guideline"
	"preludehealth/backend/ent/guidelinechunk"
	"preludehealth/backend/ent/guidelinerelation"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
)

func (f *Feature) carriedItems(ctx context.Context, episodeID uuid.UUID, fits map[uuid.UUID]care.ExerciseFit) ([]ItemDTO, error) {
	carried := []ItemDTO{}
	latest, err := f.DB.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(episodeID)).
		Order(ent.Desc(roadmapversion.FieldVersionNo)).First(ctx)
	if ent.IsNotFound(err) {
		return carried, nil
	}
	if err != nil || latest.Status != roadmapversion.StatusOutdated {
		return carried, err
	}
	written, err := f.itemDTOs(ctx, latest)
	if err != nil {
		return nil, err
	}

	if err := f.addAIReasons(ctx, latest.ID, written); err != nil {
		return nil, err
	}

	for _, item := range written {
		fit, isInUse := fits[item.TechniqueID]
		if !isInUse || regionProblem(fit, item.BodyRegion) != "" {
			continue
		}
		group := fit.In(item.BodyRegion).Group
		if group != care.FitSuitable && group != care.FitCaution {
			continue
		}
		if item.Citations, err = f.citationsInForce(ctx, item.Citations); err != nil {
			return nil, err
		}
		item.IsDoctorAdded = len(item.Citations) == 0
		item.IsSelfChecked = false
		carried = append(carried, item)
	}
	return carried, nil
}

func (f *Feature) citationsInForce(ctx context.Context, citations []CitationDTO) ([]CitationDTO, error) {
	kept := []CitationDTO{}
	for _, citation := range citations {
		inForce, err := f.passagesInForce(ctx, f.DB, citation.PassageID)
		if err != nil {
			return nil, err
		}
		if len(inForce) > 0 {
			kept = append(kept, citation)
		}
	}
	return kept, nil
}

func (f *Feature) passagesInForce(ctx context.Context, db *ent.Client, ids ...int64) ([]*ent.GuidelineChunk, error) {
	inEffect := guideline.EffectiveOnLTE(f.Today())
	isReplaced := guideline.HasReplacedOrAmendedByWith(
		guidelinerelation.KindEQ(guidelinerelation.KindReplaces), guidelinerelation.HasGuidelineWith(inEffect),
	)
	return db.GuidelineChunk.Query().Where(
		guidelinechunk.IDIn(ids...),
		guidelinechunk.HasRevisionWith(
			guidelinerevision.StatusEQ(guidelinerevision.StatusPublished),
			guidelinerevision.HasGuidelineWith(inEffect, guideline.Not(isReplaced)),
		),
	).All(ctx)
}
