package treatment

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapcitation"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
)

const sourcesChangedReason = "Tài liệu mà lộ trình trích dẫn đã đổi"

func (f *Feature) UpdateSources(ctx context.Context) error {
	citations, err := f.DB.RoadmapCitation.Query().Where(
		roadmapcitation.HasRoadmapItemWith(roadmapitem.HasRoadmapVersionWith(
			roadmapversion.StatusIn(roadmapversion.StatusDraft, roadmapversion.StatusApproved),
			roadmapversion.HasEpisodeWith(treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted)),
		)),
	).WithRoadmapItem().All(ctx)
	if err != nil || len(citations) == 0 {
		return err
	}
	inForce, err := f.inForceAmong(ctx, f.DB, citedPassages(citations))
	if err != nil {
		return err
	}

	var back []uuid.UUID
	lost := map[uuid.UUID][]uuid.UUID{}
	for _, citation := range citations {
		isMarked := citation.InactiveSince != nil
		switch {
		case inForce[citation.GuidelineChunkID] && isMarked:
			back = append(back, citation.ID)
		case !inForce[citation.GuidelineChunkID] && !isMarked:
			versionID := citation.Edges.RoadmapItem.RoadmapVersionID
			lost[versionID] = append(lost[versionID], citation.ID)
		}
	}

	if len(back) > 0 {
		err := f.DB.RoadmapCitation.Update().Where(roadmapcitation.IDIn(back...)).ClearInactiveSince().Exec(ctx)
		if err != nil {
			return err
		}
	}
	var failures []error
	for versionID, citationIDs := range lost {
		if err := f.loseSources(ctx, versionID, citationIDs); err != nil {
			slog.ErrorContext(ctx, "a roadmap whose source changed could not be updated", "roadmap_version_id", versionID, "err", err)
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func citedPassages(citations []*ent.RoadmapCitation) []int64 {
	passages := map[int64]bool{}
	for _, citation := range citations {
		passages[citation.GuidelineChunkID] = true
	}
	return slices.Collect(maps.Keys(passages))
}

func (f *Feature) inForceAmong(ctx context.Context, db *ent.Client, passageIDs []int64) (map[int64]bool, error) {
	passages, err := f.passagesInForce(ctx, db, passageIDs...)
	if err != nil {
		return nil, err
	}
	inForce := map[int64]bool{}
	for _, passage := range passages {
		inForce[passage.ID] = true
	}
	return inForce, nil
}

func (f *Feature) loseSources(ctx context.Context, versionID uuid.UUID, citationIDs []uuid.UUID) error {
	version, err := f.DB.RoadmapVersion.Get(ctx, versionID)
	if err != nil {
		return err
	}
	cs, err := f.Case(ctx, f.DB, version.EpisodeID)
	if err != nil {
		return err
	}
	return f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		marked, err := db.RoadmapCitation.Update().
			Where(roadmapcitation.IDIn(citationIDs...), roadmapcitation.InactiveSinceIsNil()).
			SetInactiveSince(f.Now()).Save(ctx)
		if err != nil || marked == 0 {
			return err
		}
		current, err := db.RoadmapVersion.Get(ctx, versionID)
		if err != nil {
			return err
		}
		switch current.Status {
		case roadmapversion.StatusDraft:
			return f.outdateForSources(ctx, db, cs, current)
		case roadmapversion.StatusApproved:
			return f.askForReview(ctx, db, current, sourcesChangedReason)
		default:
			return nil
		}
	})
}

func (f *Feature) outdateForSources(ctx context.Context, db *ent.Client, cs *care.Case, draft *ent.RoadmapVersion) error {
	if err := draft.Update().SetStatus(roadmapversion.StatusOutdated).Exec(ctx); err != nil {
		return err
	}
	if err := f.SystemEntry(cs, "roadmap.outdated", "roadmap_version", draft.ID).Record(ctx, db); err != nil {
		return err
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "roadmap.outdated", Title: "Bản nháp cần làm lại",
		Body: "Tài liệu mà một bản nháp trích dẫn đã đổi. Mở ứng dụng để tạo bản nháp mới.",
	}, doctor)
}
