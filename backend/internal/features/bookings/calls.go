package bookings

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type CallDTO struct {
	ID               uuid.UUID       `json:"id"`
	Patient          care.PatientRef `json:"patient"`
	Kind             string          `json:"kind" enum:"choose_day,rebook,book_planned,slot_free,tell_change,ask_why_cancelled"`
	EpisodeID        *uuid.UUID      `json:"episode_id"`
	VisitID          *uuid.UUID      `json:"visit_id"`
	TherapySessionID *uuid.UUID      `json:"therapy_session_id"`
	CreatedAt        time.Time       `json:"created_at"`
	Result           *string         `json:"result"`
	DoneAt           *time.Time      `json:"done_at"`
}

// toCallDTO needs the patient loaded.
func toCallDTO(t *ent.CallTask) CallDTO {
	return CallDTO{
		ID: t.ID, Patient: care.ToPatientRef(t.Edges.Patient), Kind: string(t.Kind), EpisodeID: t.EpisodeID, VisitID: t.VisitID,
		TherapySessionID: t.TherapySessionID, CreatedAt: t.CreatedAt, Result: t.Result, DoneAt: t.DoneAt,
	}
}

type callsBody struct {
	CallTasks  []CallDTO `json:"call_tasks" doc:"Oldest first"`
	NextCursor *string   `json:"next_cursor"`
}

type callBody struct {
	CallTask CallDTO `json:"call_task"`
}

func (f *Feature) listCalls(ctx context.Context, acc *ent.Account, in *struct{ rest.Page }) (*rest.Body[callsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AppointmentsManage); err != nil {
		return nil, err
	}
	query := f.DB.CallTask.Query().Where(calltask.DoneAtIsNil()).Order(ent.Asc(calltask.FieldID)).Limit(in.Limit + 1).WithPatient()
	if cursor, ok := in.After(); ok {
		query.Where(calltask.IDGT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(in.Page, rows, func(t *ent.CallTask) uuid.UUID { return t.ID })
	out := make([]CallDTO, len(rows))
	for i, row := range rows {
		out[i] = toCallDTO(row)
	}
	return rest.OK(callsBody{out, next})
}

type CallResultInput struct {
	rest.ID
	Body struct {
		Result string `json:"result" minLength:"1" pattern:"\\S"`
	}
}

func (f *Feature) finishCall(ctx context.Context, acc *ent.Account, in *CallResultInput) (*rest.Body[callBody], error) {
	find := f.DB.CallTask.Query().Where(calltask.IDEQ(in.ID.ID)).WithPatient()
	task, err := find.Clone().Only(ctx)
	if err != nil {
		return nil, err
	}
	person := task.Edges.Patient
	actor, err := f.Require(ctx, acc, person, "call_task", task.ID, reception)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		done, err := db.CallTask.Update().Where(calltask.IDEQ(task.ID), calltask.DoneAtIsNil()).
			SetResult(in.Body.Result).SetDoneAt(f.Now()).SetDoneBy(acc.ID).Save(ctx)
		if err != nil || done == 0 {
			return err
		}
		return f.Log(ctx, db, actor, &care.Case{Patient: person}, "patient.phoned", "call_task", task.ID)
	})
	if err != nil {
		return nil, err
	}
	if task, err = find.Only(ctx); err != nil {
		return nil, err
	}
	return rest.OK(callBody{toCallDTO(task)})
}
