package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
)

type suggestedByAI map[exercise]*string

func suggestedAmong(items []*ent.RoadmapItem) suggestedByAI {
	suggested := suggestedByAI{}
	for _, item := range items {
		if item.Origin == roadmapitem.OriginAi {
			suggested[exerciseOf(item)] = item.AiReason
		}
	}
	return suggested
}

func suggestedBefore(ctx context.Context, db *ent.Client, draft *ent.RoadmapVersion) (suggestedByAI, error) {
	isRunning := roadmapversion.StatusEQ(roadmapversion.StatusApproved)
	isJustOutdated := roadmapversion.And(
		roadmapversion.StatusEQ(roadmapversion.StatusOutdated), roadmapversion.VersionNoEQ(draft.VersionNo-1),
	)
	items, err := db.RoadmapItem.Query().Where(
		roadmapitem.OriginEQ(roadmapitem.OriginAi),
		roadmapitem.HasRoadmapVersionWith(
			roadmapversion.EpisodeIDEQ(draft.EpisodeID), roadmapversion.Or(isRunning, isJustOutdated),
		),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	return suggestedAmong(items), nil
}

func (f *Feature) addAIReasons(ctx context.Context, versionID uuid.UUID, shown []ItemDTO) error {
	stored, err := itemsOf(ctx, f.DB, versionID)
	if err != nil {
		return err
	}
	suggested := suggestedAmong(stored)
	for i, item := range shown {
		shown[i].AIReason = suggested[exercise{item.TechniqueID, item.BodyRegion}]
	}
	return nil
}

func (f *Feature) addSuggestionNotes(
	ctx context.Context, actor care.Actor, version *ent.RoadmapVersion, dto *RoadmapDTO,
) error {
	if !seesDrafts(actor) {
		return nil
	}
	dto.DroppedSuggestions = version.DroppedSuggestions
	return f.addAIReasons(ctx, version.ID, dto.Items)
}
