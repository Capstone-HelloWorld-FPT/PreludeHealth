package bookings

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type CallDTO struct {
	ID               uuid.UUID       `json:"id"`
	Patient          care.PatientRef `json:"patient"`
	Kind             string          `json:"kind" enum:"choose_day,rebook,book_planned,slot_free,tell_change,ask_why_cancelled,stop_exercising,sign_again,find_representative"`
	EpisodeID        *uuid.UUID      `json:"episode_id"`
	VisitID          *uuid.UUID      `json:"visit_id"`
	TherapySessionID *uuid.UUID      `json:"therapy_session_id"`
	CreatedAt        time.Time       `json:"created_at"`
	Outcome          *string         `json:"outcome" enum:"reached,no_answer,wrong_number,wants_to_stop,in_hospital"`
	Result           *string         `json:"result"`
	DoneAt           *time.Time      `json:"done_at"`
}

// toCallDTO needs the patient loaded.
func toCallDTO(t *ent.CallTask) CallDTO {
	return CallDTO{
		ID: t.ID, Patient: care.ToPatientRef(t.Edges.Patient), Kind: string(t.Kind), EpisodeID: t.EpisodeID, VisitID: t.VisitID,
		TherapySessionID: t.TherapySessionID, CreatedAt: t.CreatedAt, Outcome: (*string)(t.Outcome), Result: t.Result, DoneAt: t.DoneAt,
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
		Result  string `json:"result" minLength:"1" pattern:"\\S"`
		Outcome string `json:"outcome,omitempty" enum:"reached,no_answer,wrong_number,wants_to_stop,in_hospital" doc:"reached when left out. The call comes back when nobody was reached"`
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
	outcome := calltask.OutcomeReached
	if in.Body.Outcome != "" {
		outcome = calltask.Outcome(in.Body.Outcome)
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		done, err := db.CallTask.Update().Where(calltask.IDEQ(task.ID), calltask.DoneAtIsNil()).
			SetOutcome(outcome).SetResult(in.Body.Result).SetDoneAt(f.Now()).SetDoneBy(acc.ID).Save(ctx)
		if err != nil || done == 0 {
			return err
		}
		if err := f.Log(ctx, db, actor, &care.Case{Patient: person}, "patient.phoned", "call_task", task.ID); err != nil {
			return err
		}
		return f.afterCall(ctx, db, task, outcome)
	})
	if err != nil {
		return nil, err
	}
	if task, err = find.Only(ctx); err != nil {
		return nil, err
	}
	return rest.OK(callBody{toCallDTO(task)})
}

// afterCall has somebody phone again when nobody was reached, and tells the main doctor what they have to decide.
func (f *Feature) afterCall(ctx context.Context, db *ent.Client, task *ent.CallTask, outcome calltask.Outcome) error {
	body := ""
	switch outcome {
	case calltask.OutcomeReached:
		return nil
	case calltask.OutcomeWantsToStop:
		body = "Người bệnh muốn dừng điều trị. Hãy tư vấn trước khi đóng đợt."
	case calltask.OutcomeInHospital:
		body = "Người bệnh đang nằm viện. Mở hồ sơ để ghi nhận."
	default:
		about := care.About{EpisodeID: care.Or0(task.EpisodeID), VisitID: care.Or0(task.VisitID), SessionID: care.Or0(task.TherapySessionID)}
		if err := f.AskToCall(ctx, db, task.PatientID, task.Kind, about); err != nil {
			return err
		}
		if err := f.RequirePhoned(ctx, db, task.PatientID); err != nil {
			// Not often enough yet, or the clinic hasn't said how often.
			if _, ok := errors.AsType[*rest.Refusal](err); ok {
				return nil
			}
			return err
		}
		body = "Đã gọi đủ số lần mà không liên lạc được người bệnh. Mở hồ sơ để quyết định."
	}
	episode, err := db.TreatmentEpisode.Query().
		Where(treatmentepisode.PatientIDEQ(task.PatientID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	doctorID, err := care.MainDoctorID(ctx, db, episode.ID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{Type: "patient.phoned", Title: "Lễ tân đã gọi người bệnh", Body: body}, doctorID)
}

// RequirePhoned refuses until the reception phoned on enough different days, within the clinic's window, without
// reaching anybody since.
func (f *Feature) RequirePhoned(ctx context.Context, db *ent.Client, patientID uuid.UUID) error {
	atLeast, err := settings.Number(ctx, db, "contact_attempts_min")
	if err != nil {
		return err
	}
	window, err := settings.Number(ctx, db, "contact_attempts_window_days")
	if err != nil {
		return err
	}
	calls, err := db.CallTask.Query().Where(calltask.PatientIDEQ(patientID), calltask.OutcomeNotNil()).
		Order(ent.Desc(calltask.FieldDoneAt)).All(ctx)
	if err != nil {
		return err
	}
	// Each on another day, and at another time of day: two-hour blocks of the clinic's clock.
	days, hours := map[time.Time]bool{}, map[int]bool{}
	for _, call := range calls {
		// Calls of an earlier absence say nothing about this one.
		if calls[0].DoneAt.Before(f.Now().AddDate(0, 0, -window)) {
			break
		}
		if *call.Outcome != calltask.OutcomeNoAnswer && *call.Outcome != calltask.OutcomeWrongNumber ||
			call.DoneAt.Before(calls[0].DoneAt.AddDate(0, 0, -window)) {
			break
		}
		days[care.DateOf(*call.DoneAt)] = true
		hours[care.InClinicTime(*call.DoneAt).Hour()/2] = true
	}
	if len(days) < atLeast {
		return rest.Refuse("not_phoned_enough",
			fmt.Sprintf("Lễ tân cần gọi vào ít nhất %d ngày khác nhau trong %d ngày qua. Hiện mới được %d ngày.", atLeast, window, len(days)))
	}
	if len(hours) < atLeast {
		return rest.Refuse("not_phoned_enough",
			fmt.Sprintf("Lễ tân cần gọi vào ít nhất %d khung giờ khác nhau. Hiện mới được %d khung giờ.", atLeast, len(hours)))
	}
	return nil
}
