package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapcitation"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type DraftInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		DraftItems
	}
}

type RedraftInput struct {
	rest.ID
	Body DraftItems
}

// requireNoDraft keeps an episode to one draft at a time.
func requireNoDraft(ctx context.Context, db *ent.Client, episodeID uuid.UUID) error {
	hasDraft, err := db.RoadmapVersion.Query().
		Where(roadmapversion.EpisodeIDEQ(episodeID), roadmapversion.StatusEQ(roadmapversion.StatusDraft)).Exist(ctx)
	if err == nil && hasDraft {
		err = rest.Refuse("draft_exists", "Đã có một bản nháp đang mở. Hãy sửa hoặc duyệt/từ chối bản đó trước.")
	}
	return err
}

// createDraft starts a new version. Nobody but the main doctor sees it until they approve it.
func (f *Feature) createDraft(ctx context.Context, acc *ent.Account, in *DraftInput) (*rest.Body[roadmapBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID.ID, approver)
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "roadmap.draft", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		if err := mayDraft(ctx, db, cs); err != nil {
			return uuid.Nil, err
		}
		versions := db.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(cs.Episode.ID))
		if err := requireNoDraft(ctx, db, cs.Episode.ID); err != nil {
			return uuid.Nil, err
		}
		versionNo := 1
		latest, err := versions.Order(ent.Desc(roadmapversion.FieldVersionNo)).First(ctx)
		if err == nil {
			versionNo = latest.VersionNo + 1
		} else if !ent.IsNotFound(err) {
			return uuid.Nil, err
		}
		examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
		if err != nil {
			return uuid.Nil, err
		}
		create := db.RoadmapVersion.Create().SetEpisodeID(cs.Episode.ID).SetVersionNo(versionNo).
			SetClinicalRecordID(examination.ID).SetCreatedBy(acc.ID).SetCreatedAt(f.Now())
		running, err := care.ApprovedRoadmap(ctx, db, cs.Episode.ID)
		if err != nil {
			return uuid.Nil, err
		}
		if running != nil {
			create.SetBasedOnVersionID(running.ID)
		}
		draft, err := create.Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.storeItems(ctx, db, draft, in.Body.Items); err != nil {
			return uuid.Nil, err
		}
		return draft.ID, f.Log(ctx, db, actor, cs, "roadmap.drafted", "roadmap_version", draft.ID)
	})
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, id)
}

// changeDraft replaces the exercises of a draft.
func (f *Feature) changeDraft(ctx context.Context, acc *ent.Account, in *RedraftInput) (*rest.Body[roadmapBody], error) {
	actor, cs, _, err := f.openVersion(ctx, acc, in.ID.ID, approver)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		draft, err := db.RoadmapVersion.Get(ctx, in.ID.ID)
		if err != nil {
			return err
		}
		if err := requireDraft(draft); err != nil {
			return err
		}
		isSame, err := isDraftedAs(ctx, db, draft.ID, in.Body.Items)
		if err != nil || isSame {
			return err
		}
		ofDraft := roadmapitem.RoadmapVersionIDEQ(draft.ID)
		if _, err := db.RoadmapCitation.Delete().Where(roadmapcitation.HasRoadmapItemWith(ofDraft)).Exec(ctx); err != nil {
			return err
		}
		if _, err := db.RoadmapItem.Delete().Where(ofDraft).Exec(ctx); err != nil {
			return err
		}
		if err := f.storeItems(ctx, db, draft, in.Body.Items); err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "roadmap.draft_changed", "roadmap_version", draft.ID)
	})
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, in.ID.ID)
}
