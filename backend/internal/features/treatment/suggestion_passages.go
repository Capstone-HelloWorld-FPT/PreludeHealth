package treatment

import (
	"cmp"
	"context"
	"log/slog"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

func (f *Feature) offerFor(ctx context.Context, ground suggestionGround) (suggestionOffer, error) {
	examination := ground.examination
	clinicalStage, err := care.ConfirmedStage(ctx, f.DB, examination.EpisodeID)
	if err != nil {
		return suggestionOffer{}, err
	}
	assessment, err := assessmentOf(ctx, f.DB, examination.ID)
	if err != nil {
		return suggestionOffer{}, err
	}
	var timeStage *stageassessment.TimeStage
	if assessment != nil {
		timeStage = assessment.TimeStage
	}

	passagesOf := map[uuid.UUID][]*ent.GuidelineChunk{}
	candidates := make([]suggestionCandidate, len(ground.suitable))
	for i, option := range ground.suitable {
		passages, isLookedUp := passagesOf[option.TechniqueID]
		if !isLookedUp {
			if passages, err = f.passagesFor(ctx, option.TechniqueID); err != nil {
				return suggestionOffer{}, err
			}
			passagesOf[option.TechniqueID] = passages
		}
		candidates[i] = suggestionCandidate{option: option, passages: passages}
	}
	return offerOf(examination, clinicalStage, timeStage, candidates), nil
}

func (f *Feature) passagesFor(ctx context.Context, techniqueID uuid.UUID) ([]*ent.GuidelineChunk, error) {
	technique, err := f.DB.Technique.Get(ctx, techniqueID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	if technique.GuidelineChunkID != nil {
		ids = append(ids, *technique.GuidelineChunkID)
	}
	if f.Library != nil {
		found, err := f.passagesNaming(ctx, technique.Name)
		if err != nil {
			slog.WarnContext(ctx, "could not search the guidelines for a suggestion", "err", err)
			return nil, errAIUnavailable()
		}
		for _, passage := range found {
			ids = append(ids, passage.ChunkID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	passages, err := f.passagesInForce(ctx, f.DB, ids...)
	slices.SortFunc(passages, func(a, b *ent.GuidelineChunk) int { return cmp.Compare(a.ID, b.ID) })
	return passages, err
}

func (f *Feature) requireStillInForce(ctx context.Context, db *ent.Client, kept []suggestion) error {
	var cited []int64
	for _, it := range kept {
		cited = append(cited, it.item.PassageIDs...)
	}
	slices.Sort(cited)
	cited = slices.Compact(cited)

	inForce, err := f.passagesInForce(ctx, db, cited...)
	if err != nil {
		return err
	}
	if len(inForce) < len(cited) {
		return rest.Refuse("examination_changed", "Hướng dẫn chuyên môn vừa thay đổi. Hãy thử lại.")
	}
	return nil
}
