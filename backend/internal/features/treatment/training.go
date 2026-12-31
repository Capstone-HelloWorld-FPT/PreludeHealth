package treatment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciseresult"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/therapysessionrevision"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type ResultDTO struct {
	ID         uuid.UUID       `json:"id"`
	ItemID     uuid.UUID       `json:"item_id"`
	Name       string          `json:"name"`
	Result     string          `json:"result" enum:"done,partial,not_done"`
	Reason     *string         `json:"reason"`
	DoneOn     string          `json:"done_on" format:"date"`
	IsHome     bool            `json:"is_home"`
	RecordedBy care.AccountRef `json:"recorded_by"`
}

type resultsBody struct {
	Results []ResultDTO `json:"results" doc:"The last 100 in 30 days, newest first"`
}

func toResultDTO(r *ent.ExerciseResult) ResultDTO {
	return ResultDTO{
		ID: r.ID, ItemID: r.RoadmapItemID, Name: r.Edges.RoadmapItem.Title, Result: string(r.Result), Reason: r.Reason,
		DoneOn: *care.Day(&r.DoneOn), IsHome: r.TherapySessionID == nil, RecordedBy: care.ToAccountRef(r.Edges.Recorder),
	}
}

// results shows how the exercises went, at the clinic and at home.
func (f *Feature) results(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[resultsBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID, append(slices.Clone(viewers),
		care.Party{Relation: care.Decider}, care.Party{Relation: care.Patient},
		care.Party{Relation: care.Caregiver, Group: care.ProgressGroup})...)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	rows, err := f.DB.ExerciseResult.Query().
		Where(exerciseresult.EpisodeIDEQ(in.ID), exerciseresult.DoneOnGTE(f.Today().AddDate(0, 0, -30))).
		Order(ent.Desc(exerciseresult.FieldDoneOn, exerciseresult.FieldID)).Limit(100).WithRoadmapItem().WithRecorder().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ResultDTO, len(rows))
	for i, row := range rows {
		out[i] = toResultDTO(row)
	}
	return rest.OK(resultsBody{out})
}

type SessionWorkDTO struct {
	ID               uuid.UUID       `json:"id"`
	EpisodeID        uuid.UUID       `json:"episode_id"`
	OrderID          uuid.UUID       `json:"order_id"`
	Patient          care.PatientRef `json:"patient"`
	StartsAt         time.Time       `json:"starts_at"`
	Status           string          `json:"status" enum:"booked,checked_in,recorded,not_done,missed,cancelled"`
	IsAssessmentOnly bool            `json:"is_assessment_only"`
	Blocked          *string         `json:"blocked" doc:"Why no exercise may be done now, or null"`
	Exercises        []ItemDTO       `json:"exercises" doc:"Those of the therapist's skill"`
	Systolic         *int            `json:"systolic"`
	Diastolic        *int            `json:"diastolic"`
	Pulse            *int            `json:"pulse"`
	Note             *string         `json:"note"`
	Results          []ResultDTO     `json:"results"`
	MayRecord        bool            `json:"may_record"`
	RecordVersion    int             `json:"record_version" doc:"Which version of the record this is, from 1"`
}

type sessionWorkBody struct {
	Session SessionWorkDTO `json:"session"`
}

var recorders = []care.Party{
	{Relation: care.Therapist, Permission: rbac.TherapySessionsRecord},
	{Relation: care.CoveringTherapist, Permission: rbac.TherapySessionsRecord},
	{Relation: care.AssessingTherapist, Permission: rbac.TherapySessionsRecord},
}

// leads says whether this is the session's own therapist, or the one who covers it. Whoever only scores the patient leads
// nothing else.
func leads(actor care.Actor, s *ent.TherapySession) bool {
	if actor.IsOutsider {
		return true
	}
	if actor.Is(care.AssessingTherapist) && !s.IsAssessmentOnly {
		return false
	}
	if s.CoveringTherapistID != nil {
		return *s.CoveringTherapistID == actor.Account.ID
	}
	return s.TherapistID == actor.Account.ID
}

func (f *Feature) sessionWork(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[sessionWorkBody], error) {
	s, err := f.DB.TherapySession.Query().Where(therapysession.IDEQ(in.ID)).WithOrder().Only(ctx)
	if err != nil {
		return nil, err
	}
	assessor := care.Party{Relation: care.AssessingTherapist, Permission: rbac.RoadmapsView}
	actor, cs, err := f.openEpisode(ctx, acc, s.EpisodeID, append(slices.Clone(viewers), assessor)...)
	if err != nil {
		return nil, err
	}
	if actor.Is(care.AssessingTherapist) && !leads(actor, s) {
		return nil, f.Refuse(ctx, acc, cs.Patient, "therapy_session", s.ID)
	}
	if err := f.LogView(ctx, actor, cs, "therapy_session", s.ID); err != nil {
		return nil, err
	}
	dto, err := f.toSessionWork(ctx, s, cs)
	if err != nil {
		return nil, err
	}
	recorder, may, err := f.Find(ctx, acc, cs.Patient, recorders...)
	if err != nil {
		return nil, err
	}
	dto.MayRecord = may && leads(recorder, s) && s.Status == therapysession.StatusCheckedIn
	return rest.OK(sessionWorkBody{dto})
}

// toSessionWork needs the order loaded.
func (f *Feature) toSessionWork(ctx context.Context, s *ent.TherapySession, cs *care.Case) (SessionWorkDTO, error) {
	dto := SessionWorkDTO{
		ID: s.ID, EpisodeID: s.EpisodeID, OrderID: s.OrderID, Patient: care.ToPatientRef(cs.Patient), StartsAt: s.StartsAt, Status: string(s.Status),
		IsAssessmentOnly: s.IsAssessmentOnly, Exercises: []ItemDTO{}, Results: []ResultDTO{},
		Systolic: s.Systolic, Diastolic: s.Diastolic, Pulse: s.Pulse, Note: s.Note,
	}
	version, err := f.trainable(ctx, f.DB, cs)
	if err == nil {
		err = f.requireRecentlySeen(ctx, f.DB, cs)
	}
	if err == nil && !s.IsAssessmentOnly {
		err = requireLimits(ctx, f.DB)
	}
	if refusal, ok := errors.AsType[*rest.Refusal](err); ok {
		dto.Blocked = &refusal.Detail
	} else if err != nil {
		return dto, err
	}
	if version != nil && !s.IsAssessmentOnly {
		items, err := f.itemDTOs(ctx, version)
		if err != nil {
			return dto, err
		}
		for _, item := range items {
			if item.Skill == string(s.Edges.Order.Skill) {
				dto.Exercises = append(dto.Exercises, item)
			}
		}
	}
	earlier, err := f.DB.TherapySessionRevision.Query().Where(therapysessionrevision.TherapySessionIDEQ(s.ID)).Count(ctx)
	if err != nil {
		return dto, err
	}
	dto.RecordVersion = earlier + 1
	rows, err := f.DB.ExerciseResult.Query().Where(exerciseresult.TherapySessionIDEQ(s.ID)).
		Order(ent.Asc(exerciseresult.FieldID)).WithRoadmapItem().WithRecorder().All(ctx)
	for _, row := range rows {
		dto.Results = append(dto.Results, toResultDTO(row))
	}
	return dto, err
}

type SessionResultInput struct {
	ItemID uuid.UUID `json:"item_id"`
	Result string    `json:"result" enum:"done,partial,not_done"`
	Reason string    `json:"reason,omitempty" maxLength:"500" doc:"Required unless it was done"`
}

type RecordInput struct {
	rest.ID
	Body struct {
		Systolic  *int                 `json:"systolic,omitempty" minimum:"40" maximum:"300" doc:"Needed before any exercise"`
		Diastolic *int                 `json:"diastolic,omitempty" minimum:"20" maximum:"200"`
		Pulse     *int                 `json:"pulse,omitempty" minimum:"20" maximum:"250"`
		Results   []SessionResultInput `json:"results" maxItems:"30" doc:"Empty for a session that only assesses"`
		Note      string               `json:"note,omitempty" maxLength:"2000"`
	}
}

// recordSession finishes a session once. Nothing is trained while the patient may not exercise, or with a blood pressure
// or pulse outside the clinic's limits.
func (f *Feature) recordSession(ctx context.Context, acc *ent.Account, in *RecordInput) (*rest.Body[sessionWorkBody], error) {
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
		// Sent twice: the first one counts.
		if s.RecordedBy != nil && *s.RecordedBy == acc.ID {
			return nil
		}
		if s.Status != therapysession.StatusCheckedIn {
			return rest.Refuse("wrong_state", "Người bệnh chưa được tiếp nhận vào buổi tập này.")
		}
		return f.storeSession(ctx, db, actor, cs, s, in)
	})
	if err != nil {
		return nil, err
	}
	if s, err = f.DB.TherapySession.Query().Where(therapysession.IDEQ(id)).WithOrder().Only(ctx); err != nil {
		return nil, err
	}
	dto, err := f.toSessionWork(ctx, s, cs)
	if err != nil {
		return nil, err
	}
	return rest.OK(sessionWorkBody{dto})
}

func (f *Feature) storeSession(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession, in *RecordInput,
) error {
	body := &in.Body
	record := sessionRecord{
		Systolic: body.Systolic, Diastolic: body.Diastolic, Pulse: body.Pulse, Results: body.Results, Note: body.Note,
		DoneOn: f.Today(),
	}
	if err := f.storeRecord(ctx, db, actor, cs, s, record); err != nil {
		return err
	}
	return f.Log(ctx, db, actor, cs, "therapy_session.recorded", "therapy_session", s.ID)
}

type sessionRecord struct {
	Systolic, Diastolic, Pulse *int
	Results                    []SessionResultInput
	Note                       string
	DoneOn                     time.Time
	// Version is the roadmap whose exercises were done. Nil is the one in use.
	Version uuid.UUID
}

func (f *Feature) storeRecord(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession, record sessionRecord,
) error {
	note := textOrNil(record.Note)
	isTrained := slices.ContainsFunc(record.Results, func(it SessionResultInput) bool { return it.Result != "not_done" })
	if len(record.Results) == 0 && note == nil {
		return rest.Invalid("note", "Hãy ghi nhận xét của bạn.")
	}
	if len(record.Results) > 0 {
		if s.IsAssessmentOnly {
			return rest.Refuse("assessment_only", "Buổi này chỉ để lượng giá người bệnh.")
		}
		if err := f.checkResults(ctx, db, cs, s, record, isTrained); err != nil {
			return err
		}
	}
	if isTrained {
		if err := checkVitals(ctx, db, record.Systolic, record.Diastolic, record.Pulse); err != nil {
			return err
		}
	} else if err := f.tellOfVitals(ctx, db, cs, record); err != nil {
		return err
	}
	err := db.ExerciseResult.MapCreateBulk(record.Results, func(create *ent.ExerciseResultCreate, i int) {
		it := record.Results[i]
		create.SetEpisodeID(s.EpisodeID).SetRoadmapItemID(it.ItemID).SetTherapySessionID(s.ID).
			SetResult(exerciseresult.Result(it.Result)).SetNillableReason(textOrNil(it.Reason)).SetDoneOn(record.DoneOn).
			SetRecordedBy(actor.Account.ID).SetCreatedAt(f.Now())
	}).Exec(ctx)
	if err != nil {
		return err
	}
	status := therapysession.StatusRecorded
	if !s.IsAssessmentOnly && !isTrained {
		status = therapysession.StatusNotDone
	}
	// Whatever the new record leaves out is cleared, so a correction doesn't keep the old value.
	update := s.Update().SetStatus(status).SetRecordedBy(actor.Account.ID).SetRecordedAt(f.Now())
	setOrClear(record.Systolic, update.SetSystolic, update.ClearSystolic)
	setOrClear(record.Diastolic, update.SetDiastolic, update.ClearDiastolic)
	setOrClear(record.Pulse, update.SetPulse, update.ClearPulse)
	setOrClear(note, update.SetNote, update.ClearNote)
	return update.Exec(ctx)
}

func setOrClear[T, B any](value *T, set func(T) B, clear func() B) {
	if value == nil {
		clear()
	} else {
		set(*value)
	}
}

// tellOfVitals tells the main doctor when nothing was trained and the blood pressure or pulse was outside the limits.
func (f *Feature) tellOfVitals(ctx context.Context, db *ent.Client, cs *care.Case, record sessionRecord) error {
	if record.Systolic == nil || record.Diastolic == nil || record.Pulse == nil {
		return nil
	}
	err := checkVitals(ctx, db, record.Systolic, record.Diastolic, record.Pulse)
	refusal, ok := errors.AsType[*rest.Refusal](err)
	if !ok {
		return err
	}
	// Without the clinic's limits there is nothing to compare with.
	if refusal.Code != "vitals_out_of_range" {
		return nil
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "session.vitals_out_of_range", Title: "Người bệnh không tập vì huyết áp hoặc mạch",
		Body: "Huyết áp hoặc mạch nằm ngoài giới hạn. Mở ứng dụng để xem.",
	}, doctor)
}

func (f *Feature) checkResults(
	ctx context.Context, db *ent.Client, cs *care.Case, s *ent.TherapySession, record sessionRecord, isTrained bool,
) error {
	results, versionID := record.Results, record.Version
	// A correction is about what already happened, so only the exercises and reasons are checked again.
	if versionID == uuid.Nil {
		version, err := f.trainable(ctx, db, cs)
		// What wasn't done can always be written down.
		if err != nil && (isTrained || version == nil) {
			return err
		}
		if isTrained {
			if err := f.requireRecentlySeen(ctx, db, cs); err != nil {
				return err
			}
		}
		versionID = version.ID
	}
	items, err := itemsOf(ctx, db, versionID)
	if err != nil {
		return err
	}
	var locked map[uuid.UUID]bool
	if record.Version == uuid.Nil {
		version, err := db.RoadmapVersion.Get(ctx, versionID)
		if err != nil {
			return err
		}
		stopped, err := f.limitsOf(ctx, version, items)
		if err != nil {
			return err
		}
		locked = stopped.locked
	}
	for i, result := range results {
		field := fmt.Sprintf("results[%d]", i)
		at := slices.IndexFunc(items, func(it *ent.RoadmapItem) bool { return it.ID == result.ItemID })
		isRepeated := slices.ContainsFunc(results[:i], func(it SessionResultInput) bool { return it.ItemID == result.ItemID })
		switch {
		case at < 0 || isRepeated || string(items[at].Edges.Technique.Skill) != string(s.Edges.Order.Skill):
			return rest.Invalid(field+".item_id", "Hãy chọn mỗi bài tập một lần trong lộ trình đang áp dụng.")
		case result.Result != "not_done" && locked[result.ItemID]:
			return refuseItem("exercise_locked", "Bài tập này đang bị khóa: %s.", items[at])
		case result.Result != "done" && strings.TrimSpace(result.Reason) == "":
			return rest.Invalid(field+".reason", "Hãy ghi rõ lý do chưa hoàn thành bài tập.")
		}
	}
	return nil
}

// requireRecentlySeen: somebody who stayed away for long is examined again before they go on training at the clinic.
func (f *Feature) requireRecentlySeen(ctx context.Context, db *ent.Client, cs *care.Case) error {
	days, isSet, err := settings.NumberIfSet(ctx, db, "reassess_after_absent_days")
	if err != nil || !isSet {
		return err
	}
	last, err := db.TherapySession.Query().Where(therapysession.EpisodeIDEQ(cs.Episode.ID), therapysession.StatusEQ(therapysession.StatusRecorded)).
		Order(ent.Desc(therapysession.FieldRecordedAt)).First(ctx)
	if ent.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	seen := *last.RecordedAt
	examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if examination != nil && examination.RecordedAt.After(seen) {
		seen = examination.RecordedAt
	}
	if f.Today().After(care.DateOf(seen).AddDate(0, 0, days)) {
		return rest.Refuse("absent_too_long", "Người bệnh đã vắng lâu ngày. Bác sĩ chính cần khám lại trước khi tiếp tục.")
	}
	return nil
}

var vitalLimits = []string{
	"training_systolic_min", "training_systolic_max", "training_diastolic_max", "training_pulse_min", "training_pulse_max",
}

// requireLimits: until the clinic has decided its limits, only an assessment may be done.
func requireLimits(ctx context.Context, db *ent.Client) error {
	for _, key := range vitalLimits {
		if _, isSet, err := settings.NumberIfSet(ctx, db, key); err != nil || !isSet {
			if err != nil {
				return err
			}
			return rest.Refuse("limits_missing", "Phòng khám chưa đặt ngưỡng huyết áp và mạch nên chỉ mở buổi đánh giá.")
		}
	}
	return nil
}

// checkVitals refuses with setting_missing until the clinic has decided its limits.
func checkVitals(ctx context.Context, db *ent.Client, systolic, diastolic, pulse *int) error {
	if systolic == nil || diastolic == nil || pulse == nil {
		return rest.Invalid("systolic", "Hãy đo huyết áp và mạch trước khi tập.")
	}
	limits := map[string]int{}
	for _, key := range vitalLimits {
		limit, err := settings.Number(ctx, db, key)
		if err != nil {
			return err
		}
		limits[key] = limit
	}
	if *systolic < limits["training_systolic_min"] || *systolic > limits["training_systolic_max"] ||
		*diastolic > limits["training_diastolic_max"] || *pulse < limits["training_pulse_min"] || *pulse > limits["training_pulse_max"] {
		return rest.Refuse("vitals_out_of_range", "Huyết áp hoặc mạch nằm ngoài giới hạn của phòng khám nên hôm nay không tập.")
	}
	return nil
}

type HomeExerciseDTO struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Dose        *string   `json:"dose"`
	Frequency   *string   `json:"frequency"`
	StopSigns   *string   `json:"stop_signs"`
	SafetyNote  *string   `json:"safety_note"`
	Support     *string   `json:"support" doc:"Who helps at home"`
	StopWhen    *string   `json:"stop_when"`
	Days        []int     `json:"days" doc:"From 1 for Monday to 7 for Sunday"`
	IsToday     bool      `json:"is_today"`
	TimesPerDay int       `json:"times_per_day"`
	DoneToday   int       `json:"done_today"`
}

type myExercisesBody struct {
	Patient   care.PatientRef   `json:"patient"`
	EpisodeID *uuid.UUID        `json:"episode_id" doc:"Null while they aren't in treatment"`
	State     string            `json:"state" enum:"none,not_agreed,paused,alert,active" doc:"Exercises are listed only while active"`
	Exercises []HomeExerciseDTO `json:"exercises"`
}

// mine finds the caller's own open episode, or that of the patient they decide for.
func (f *Feature) mine(ctx context.Context, acc *ent.Account) (care.Actor, *ent.Patient, *care.Case, error) {
	person, err := f.PatientOf(ctx, acc.ID)
	if err != nil {
		return care.Actor{}, nil, nil, err
	}
	actor, err := f.Require(ctx, acc, person, "patient", person.ID, care.Party{Relation: care.Decider}, care.Party{Relation: care.Patient})
	if err != nil {
		return actor, nil, nil, err
	}
	episode, err := f.DB.TreatmentEpisode.Query().
		Where(treatmentepisode.PatientIDEQ(person.ID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted)).
		Order(ent.Desc(treatmentepisode.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return actor, person, nil, nil
	}
	return actor, person, &care.Case{Patient: person, Episode: episode}, err
}

var homeStates = map[string]string{"no_roadmap": "none", "alert_open": "alert", "not_agreed": "not_agreed"}

func (f *Feature) myExercises(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[myExercisesBody], error) {
	_, person, cs, err := f.mine(ctx, acc)
	if err != nil {
		return nil, err
	}
	return f.exercisesOf(ctx, person, cs)
}

// exercisesOf is what the patient has to do at home; cs is nil while they aren't in treatment.
func (f *Feature) exercisesOf(ctx context.Context, person *ent.Patient, cs *care.Case) (*rest.Body[myExercisesBody], error) {
	out := myExercisesBody{Patient: care.ToPatientRef(person), State: "none", Exercises: []HomeExerciseDTO{}}
	if cs == nil {
		return rest.OK(out)
	}
	out.EpisodeID = &cs.Episode.ID
	version, err := f.trainable(ctx, f.DB, cs)
	if refusal, ok := errors.AsType[*rest.Refusal](err); ok {
		if out.State = homeStates[refusal.Code]; out.State == "" {
			out.State = "paused"
		}
		return rest.OK(out)
	}
	if err != nil {
		return nil, err
	}
	out.State = "active"
	items, err := itemsOf(ctx, f.DB, version.ID)
	if err != nil {
		return nil, err
	}
	stopped, err := f.limitsOf(ctx, version, items)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if !stopped.allowAtHome(item) || stopped.locked[item.ID] || item.HomeTimesPerDay == nil {
			continue
		}
		done, err := f.doneToday(ctx, f.DB, item.ID)
		if err != nil {
			return nil, err
		}
		out.Exercises = append(out.Exercises, HomeExerciseDTO{
			ID: item.ID, Name: item.Title, Dose: item.Dose, Frequency: item.Frequency, StopSigns: item.StopSigns,
			SafetyNote: item.SafetyNote, Support: item.HomeSupport, StopWhen: item.HomeStopWhen, Days: item.HomeDays,
			IsToday: f.isHomeDay(item), TimesPerDay: *item.HomeTimesPerDay, DoneToday: done,
		})
	}
	return rest.OK(out)
}

func (f *Feature) isHomeDay(item *ent.RoadmapItem) bool {
	return slices.Contains(item.HomeDays, (int(f.Today().Weekday())+6)%7+1)
}

// doneToday counts every answer of today, also that it wasn't done.
func (f *Feature) doneToday(ctx context.Context, db *ent.Client, itemID uuid.UUID) (int, error) {
	return db.ExerciseResult.Query().Where(
		exerciseresult.RoadmapItemIDEQ(itemID), exerciseresult.TherapySessionIDIsNil(), exerciseresult.DoneOnEQ(f.Today()),
	).Count(ctx)
}

type HomeResult struct {
	ClientKey uuid.UUID `json:"client_key"`
	Result    string    `json:"result" enum:"done,partial,not_done"`
	Reason    string    `json:"reason,omitempty" maxLength:"500"`
}

type HomeResultInput struct {
	rest.ID
	Body HomeResult
}

// recordAtHome keeps one answer for each time of today.
func (f *Feature) recordAtHome(ctx context.Context, acc *ent.Account, in *HomeResultInput) (*rest.Body[myExercisesBody], error) {
	actor, person, cs, err := f.mine(ctx, acc)
	if err != nil {
		return nil, err
	}
	return f.storeAtHome(ctx, acc, actor, person, cs, in.ID.ID, in.Body)
}

func (f *Feature) storeAtHome(
	ctx context.Context, acc *ent.Account, actor care.Actor, person *ent.Patient, cs *care.Case, itemID uuid.UUID, said HomeResult,
) (*rest.Body[myExercisesBody], error) {
	if cs == nil {
		return nil, rest.Refuse("no_roadmap", "Chưa có lộ trình nào được duyệt.")
	}
	_, err := f.Once(ctx, acc.ID, said.ClientKey, "exercise.record", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		version, err := f.trainable(ctx, db, cs)
		if err != nil {
			return uuid.Nil, err
		}
		items, err := itemsOf(ctx, db, version.ID)
		if err != nil {
			return uuid.Nil, err
		}
		stopped, err := f.limitsOf(ctx, version, items)
		if err != nil {
			return uuid.Nil, err
		}
		at := slices.IndexFunc(items, func(it *ent.RoadmapItem) bool { return it.ID == itemID })
		if at < 0 || !stopped.allowAtHome(items[at]) || stopped.locked[itemID] || !f.isHomeDay(items[at]) {
			return uuid.Nil, rest.Refuse("exercise_not_allowed", "Bài tập này không dành cho hôm nay.")
		}
		done, err := f.doneToday(ctx, db, itemID)
		if err != nil {
			return uuid.Nil, err
		}
		if done >= *items[at].HomeTimesPerDay {
			return uuid.Nil, rest.Refuse("already_done", "Bạn đã tập đủ số lần cho hôm nay.")
		}
		stored, err := db.ExerciseResult.Create().SetEpisodeID(cs.Episode.ID).SetRoadmapItemID(itemID).
			SetResult(exerciseresult.Result(said.Result)).SetNillableReason(textOrNil(said.Reason)).SetDoneOn(f.Today()).
			SetRecordedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		return stored.ID, f.Log(ctx, db, actor, cs, "exercise.recorded", "exercise_result", stored.ID)
	})
	if err != nil {
		return nil, err
	}
	return f.exercisesOf(ctx, person, cs)
}
