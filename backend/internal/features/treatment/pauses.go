package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type ReasonInput struct {
	rest.ID
	Body struct {
		Reason string `json:"reason" minLength:"1" pattern:"\\S"`
	}
}

// changeRunning runs change on the version in use, once the main doctor may and nobody else is changing the episode.
func (f *Feature) changeRunning(
	ctx context.Context, acc *ent.Account, id uuid.UUID,
	change func(db *ent.Client, actor care.Actor, cs *care.Case, version *ent.RoadmapVersion) error,
) (*rest.Body[roadmapBody], error) {
	actor, cs, _, err := f.openVersion(ctx, acc, id, approver)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		version, err := db.RoadmapVersion.Get(ctx, id)
		if err != nil {
			return err
		}
		if version.Status != roadmapversion.StatusApproved {
			return rest.Refuse("wrong_state", "Phiên bản này không phải là bản đang áp dụng.")
		}
		return change(db, actor, cs, version)
	})
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, actor, id)
}

func (f *Feature) pause(ctx context.Context, acc *ent.Account, in *ReasonInput) (*rest.Body[roadmapBody], error) {
	return f.changeRunning(ctx, acc, in.ID.ID, func(db *ent.Client, actor care.Actor, cs *care.Case, version *ent.RoadmapVersion) error {
		if version.PausedAt != nil {
			return nil
		}
		if err := f.stop(ctx, db, cs, version, in.Body.Reason, nil); err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "roadmap.paused", "roadmap_version", version.ID)
	})
}

// stop pauses the version. The examination is the one that found a suspected new stroke, if that is why.
func (f *Feature) stop(
	ctx context.Context, db *ent.Client, cs *care.Case, version *ent.RoadmapVersion, reason string, examinationID *uuid.UUID,
) error {
	update := version.Update().SetPauseReason(reason).SetNillablePausedByRecordID(examinationID)
	if version.PausedAt == nil {
		update.SetPausedAt(f.Now())
	}
	if err := update.Exec(ctx); err != nil {
		return err
	}
	news := care.Notice{
		Type: "roadmap.paused", Title: "Lộ trình thay đổi", Body: "Lộ trình đang tạm dừng, hãy ngừng tập. Mở ứng dụng để xem.",
	}
	if err := f.tellStaff(ctx, db, cs, news); err != nil {
		return err
	}
	isTold, err := f.TellPatientSide(ctx, db, cs.Patient, care.RoadmapGroup, news)
	if err != nil || isTold {
		return err
	}
	return f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindStopExercising, care.About{EpisodeID: cs.Episode.ID})
}

// resume needs the patient to be fit. After an emergency, today's main doctor must have found them fit again.
func (f *Feature) resume(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[roadmapBody], error) {
	return f.changeRunning(ctx, acc, in.ID, func(db *ent.Client, actor care.Actor, cs *care.Case, version *ent.RoadmapVersion) error {
		if version.PausedAt == nil {
			return nil
		}
		if err := cs.RequireActive(); err != nil {
			return err
		}
		if _, err := requireFit(ctx, db, cs.Episode); err != nil {
			return err
		}
		if version.PausedByRecordID != nil {
			decided, err := fitnessInForce(ctx, db, cs.Episode)
			if err != nil {
				return err
			}
			doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
			if err != nil {
				return err
			}
			if decided.CreatedBy != doctor {
				return rest.Refuse("not_outpatient_fit", "Bác sĩ chính phải khám lại người bệnh sau khi nghi ngờ đột quỵ mới.")
			}
		}
		if err := version.Update().ClearPausedAt().ClearPauseReason().ClearPausedByRecordID().Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "roadmap.resumed", "roadmap_version", version.ID); err != nil {
			return err
		}
		about := care.About{EpisodeID: cs.Episode.ID}
		if err := f.FinishCalls(ctx, db, about, acc.ID, calltask.KindStopExercising); err != nil {
			return err
		}
		return f.tellTreatingSide(ctx, db, cs, care.Notice{
			Type: "roadmap.resumed", Title: "Lộ trình thay đổi", Body: "Lộ trình được mở lại. Mở ứng dụng để xem.",
		})
	})
}

// review: the doctor looked again and keeps the roadmap as it is.
func (f *Feature) review(ctx context.Context, acc *ent.Account, in *ReasonInput) (*rest.Body[roadmapBody], error) {
	return f.changeRunning(ctx, acc, in.ID.ID, func(db *ent.Client, actor care.Actor, cs *care.Case, version *ent.RoadmapVersion) error {
		if version.NeedsReviewAt == nil {
			return nil
		}
		if err := version.Update().ClearNeedsReviewAt().SetReviewNote(in.Body.Reason).SetReviewedAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "roadmap.reviewed", "roadmap_version", version.ID)
	})
}
