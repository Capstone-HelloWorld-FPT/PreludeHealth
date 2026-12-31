package treatment

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciseresult"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/therapysessionrevision"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type CorrectInput struct {
	rest.ID
	Body struct {
		Version   int                  `json:"version" minimum:"1" doc:"The record_version being corrected"`
		Reason    string               `json:"reason" minLength:"1" maxLength:"500" pattern:"\\S"`
		Systolic  *int                 `json:"systolic,omitempty" minimum:"40" maximum:"300"`
		Diastolic *int                 `json:"diastolic,omitempty" minimum:"20" maximum:"200"`
		Pulse     *int                 `json:"pulse,omitempty" minimum:"20" maximum:"250"`
		Results   []SessionResultInput `json:"results" maxItems:"30"`
		Note      string               `json:"note,omitempty" maxLength:"2000"`
	}
}

// correctSession replaces a session's record with a new version. The old one is kept.
func (f *Feature) correctSession(ctx context.Context, acc *ent.Account, in *CorrectInput) (*rest.Body[sessionWorkBody], error) {
	id := in.ID.ID
	s, err := f.DB.TherapySession.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	actor, cs, err := f.openEpisode(ctx, acc, s.EpisodeID, recorders...)
	if err != nil {
		return nil, err
	}
	if !leads(actor, s) {
		return nil, f.Refuse(ctx, acc, cs.Patient, "therapy_session", id)
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		s, err := db.TherapySession.Query().Where(therapysession.IDEQ(id)).WithOrder().ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		if s.Status != therapysession.StatusRecorded && s.Status != therapysession.StatusNotDone {
			return rest.Refuse("wrong_state", "Buổi tập này chưa có kết quả để sửa.")
		}
		earlier, err := db.TherapySessionRevision.Query().Where(therapysessionrevision.TherapySessionIDEQ(id)).Count(ctx)
		if err != nil {
			return err
		}
		if in.Body.Version != earlier+1 {
			return rest.Refuse("record_changed", "Kết quả đã được sửa. Hãy tải lại rồi sửa tiếp.")
		}
		return f.storeCorrection(ctx, db, actor, cs, s, in)
	})
	if err != nil {
		return nil, err
	}
	return f.sessionWork(ctx, acc, &in.ID)
}

func (f *Feature) storeCorrection(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession, in *CorrectInput,
) error {
	old, err := db.ExerciseResult.Query().Where(exerciseresult.TherapySessionIDEQ(s.ID)).
		Order(ent.Asc(exerciseresult.FieldID)).WithRoadmapItem().All(ctx)
	if err != nil {
		return err
	}
	kept := make([]schema.RecordedResult, len(old))
	for i, row := range old {
		kept[i] = schema.RecordedResult{ItemID: row.RoadmapItemID, Result: string(row.Result), Reason: row.Reason}
	}
	err = db.TherapySessionRevision.Create().SetTherapySessionID(s.ID).SetNumber(in.Body.Version).
		SetNillableSystolic(s.Systolic).SetNillableDiastolic(s.Diastolic).SetNillablePulse(s.Pulse).SetNillableNote(s.Note).
		SetResults(kept).SetRecordedBy(*s.RecordedBy).SetRecordedAt(*s.RecordedAt).
		SetReplacedBy(actor.Account.ID).SetReplacedAt(f.Now()).SetReplaceReason(in.Body.Reason).Exec(ctx)
	if err != nil {
		return err
	}

	// The exercises that could be done are those of the roadmap the session followed, even if it has changed since.
	version := uuid.Nil
	if len(old) > 0 {
		version = old[0].Edges.RoadmapItem.RoadmapVersionID
	}
	_, err = db.ExerciseResult.Delete().Where(exerciseresult.TherapySessionIDEQ(s.ID)).Exec(ctx)
	if err != nil {
		return err
	}
	record := sessionRecord{
		Systolic: in.Body.Systolic, Diastolic: in.Body.Diastolic, Pulse: in.Body.Pulse,
		Results: slices.Clone(in.Body.Results), Note: in.Body.Note,
		// The day of the session, not the day of the correction.
		DoneOn: care.DateOf(s.StartsAt), Version: version,
	}
	if err := f.storeRecord(ctx, db, actor, cs, s, record); err != nil {
		return err
	}
	return f.Log(ctx, db, actor, cs, "therapy_session.corrected", "therapy_session", s.ID)
}

type RecordVersionDTO struct {
	Number     int                     `json:"number"`
	Systolic   *int                    `json:"systolic"`
	Diastolic  *int                    `json:"diastolic"`
	Pulse      *int                    `json:"pulse"`
	Note       *string                 `json:"note"`
	Results    []schema.RecordedResult `json:"results"`
	RecordedBy care.AccountRef         `json:"recorded_by"`
	RecordedAt time.Time               `json:"recorded_at"`
	ReplacedBy care.AccountRef         `json:"replaced_by"`
	ReplacedAt time.Time               `json:"replaced_at"`
	Reason     string                  `json:"reason" doc:"Why it was replaced"`
}

type recordVersionsBody struct {
	Versions []RecordVersionDTO `json:"versions" doc:"The replaced ones, oldest first"`
}

func (f *Feature) recordVersions(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[recordVersionsBody], error) {
	// Whoever may open the session may see what its record said before.
	if _, err := f.sessionWork(ctx, acc, in); err != nil {
		return nil, err
	}
	rows, err := f.DB.TherapySessionRevision.Query().Where(therapysessionrevision.TherapySessionIDEQ(in.ID)).
		Order(ent.Asc(therapysessionrevision.FieldNumber)).WithRecorder().WithReplacer().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RecordVersionDTO, len(rows))
	for i, row := range rows {
		out[i] = RecordVersionDTO{
			Number: row.Number, Systolic: row.Systolic, Diastolic: row.Diastolic, Pulse: row.Pulse, Note: row.Note,
			Results: row.Results, RecordedBy: care.ToAccountRef(row.Edges.Recorder), RecordedAt: row.RecordedAt,
			ReplacedBy: care.ToAccountRef(row.Edges.Replacer), ReplacedAt: row.ReplacedAt, Reason: row.ReplaceReason,
		}
	}
	return rest.OK(recordVersionsBody{out})
}
