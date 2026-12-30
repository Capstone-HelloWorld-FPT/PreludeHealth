package treatment

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type DraftInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		Name      *string   `json:"name,omitempty" maxLength:"100" doc:"Only staff see it. Left out or empty, the server names the draft"`
		DraftItems
	}
}

type RedraftInput struct {
	rest.ID
	Body struct {
		Name *string `json:"name,omitempty" maxLength:"100" doc:"Left out, the name stays. Empty, the server names the draft again"`
		DraftItems
	}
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
	actor, cs, err := f.openDraftEpisode(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "roadmap.draft", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		draft, fits, err := f.startDraft(ctx, db, actor, cs)
		if err != nil {
			return uuid.Nil, err
		}
		if name := nameAfterSaving(draft, actor.Account, in.Body.Name); name != draft.Name {
			if err := draft.Update().SetNillableName(name).Exec(ctx); err != nil {
				return uuid.Nil, err
			}
		}
		suggested, err := suggestedBefore(ctx, db, draft)
		if err != nil {
			return uuid.Nil, err
		}
		return draft.ID, f.storeItems(ctx, db, draft, fits, in.Body.Items, suggested)
	})
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, actor, id)
}

func (f *Feature) startDraft(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case,
) (*ent.RoadmapVersion, map[uuid.UUID]care.ExerciseFit, error) {
	if err := mayDraft(ctx, db, cs); err != nil {
		return nil, nil, err
	}
	if err := requireNoDraft(ctx, db, cs.Episode.ID); err != nil {
		return nil, nil, err
	}
	examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return nil, nil, err
	}
	fits, err := f.ExerciseFits.For(ctx, db, examination.ID)
	if err != nil {
		return nil, nil, err
	}
	options, err := groupedOptions(ctx, db, fits)
	if err != nil {
		return nil, nil, err
	}
	versionNo, err := nextVersionNo(ctx, db, cs.Episode.ID)
	if err != nil {
		return nil, nil, err
	}

	create := db.RoadmapVersion.Create().SetEpisodeID(cs.Episode.ID).SetVersionNo(versionNo).
		SetClinicalRecordID(examination.ID).SetExerciseGroups(toGroupedExercises(options)).
		SetName(defaultVersionName(f.Now(), care.AccountName(actor.Account))).
		SetCreatedBy(actor.Account.ID).SetCreatedAt(f.Now()).SetWaitingSince(f.Now())
	running, err := care.ApprovedRoadmap(ctx, db, cs.Episode.ID)
	if err != nil {
		return nil, nil, err
	}
	if running != nil {
		create.SetBasedOnVersionID(running.ID)
	}
	draft, err := create.Save(ctx)
	if err != nil {
		return nil, nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "roadmap.drafted", "roadmap_version", draft.ID); err != nil {
		return nil, nil, err
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return nil, nil, err
	}
	return draft, fits, f.Tell(ctx, db, care.Notice{
		Type: "roadmap.drafted", Title: "Bản nháp lộ trình đã sẵn sàng",
		Body: "Có một bản nháp lộ trình chờ bạn duyệt. Mở ứng dụng để xem.",
	}, doctor)
}

func nextVersionNo(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (int, error) {
	latest, err := db.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(episodeID)).
		Order(ent.Desc(roadmapversion.FieldVersionNo)).First(ctx)
	if ent.IsNotFound(err) {
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	return latest.VersionNo + 1, nil
}

func (f *Feature) changeDraft(ctx context.Context, acc *ent.Account, in *RedraftInput) (*rest.Body[roadmapBody], error) {
	actor, cs, _, err := f.openDraftVersion(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	savedID := in.ID.ID
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		draft, err := db.RoadmapVersion.Get(ctx, in.ID.ID)
		if err != nil {
			return err
		}
		if draft.Status == roadmapversion.StatusSuperseded {
			open, err := draftSavedAs(ctx, db, actor.Account, draft.EpisodeID, in.Body.Name, in.Body.Items)
			if open != nil {
				savedID = open.ID
				return nil
			}
			if err != nil {
				return err
			}
		}
		if err := requireDraft(draft); err != nil {
			return err
		}
		name := nameAfterSaving(draft, actor.Account, in.Body.Name)
		isSame, err := isDraftedAs(ctx, db, draft.ID, in.Body.Items)
		if err != nil || isSame && care.Or0(name) == care.Or0(draft.Name) {
			return err
		}
		before, err := itemsOf(ctx, db, draft.ID)
		if err != nil {
			return err
		}
		next, err := f.supersede(ctx, db, actor, draft, name)
		if err != nil {
			return err
		}
		fits, err := f.ExerciseFits.For(ctx, db, next.ClinicalRecordID)
		if err != nil {
			return err
		}
		if err := f.storeItems(ctx, db, next, fits, in.Body.Items, suggestedAmong(before)); err != nil {
			return err
		}
		savedID = next.ID
		return f.Log(ctx, db, actor, cs, "roadmap.draft_changed", "roadmap_version", next.ID)
	})
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, actor, savedID)
}

func draftSavedAs(
	ctx context.Context, db *ent.Client, acc *ent.Account, episodeID uuid.UUID, name *string, items []ItemInput,
) (*ent.RoadmapVersion, error) {
	open, err := db.RoadmapVersion.Query().
		Where(roadmapversion.EpisodeIDEQ(episodeID), roadmapversion.StatusEQ(roadmapversion.StatusDraft)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	isSame, err := isDraftedAs(ctx, db, open.ID, items)
	if err != nil || !isSame || care.Or0(nameAfterSaving(open, acc, name)) != care.Or0(open.Name) {
		return nil, err
	}
	return open, nil
}

func (f *Feature) supersede(
	ctx context.Context, db *ent.Client, actor care.Actor, draft *ent.RoadmapVersion, name *string,
) (*ent.RoadmapVersion, error) {
	if err := draft.Update().SetStatus(roadmapversion.StatusSuperseded).Exec(ctx); err != nil {
		return nil, err
	}
	versionNo, err := nextVersionNo(ctx, db, draft.EpisodeID)
	if err != nil {
		return nil, err
	}
	create := db.RoadmapVersion.Create().SetEpisodeID(draft.EpisodeID).SetVersionNo(versionNo).SetSource(draft.Source).
		SetClinicalRecordID(draft.ClinicalRecordID).SetNillableBasedOnVersionID(draft.BasedOnVersionID).
		SetCreatedBy(actor.Account.ID).SetCreatedAt(f.Now()).SetNillableName(name).
		SetWaitingSince(waitingSince(draft)).SetRemindersSent(draft.RemindersSent)
	if draft.ExerciseGroups != nil {
		create.SetExerciseGroups(draft.ExerciseGroups)
	}
	if draft.DroppedSuggestions != nil {
		create.SetDroppedSuggestions(draft.DroppedSuggestions)
	}
	return create.Save(ctx)
}

func waitingSince(draft *ent.RoadmapVersion) time.Time {
	if draft.WaitingSince == nil {
		return draft.CreatedAt
	}
	return *draft.WaitingSince
}
