package treatment

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/treatmentgoals"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type TreatmentGoalsDTO struct {
	ID          uuid.UUID              `json:"id"`
	VersionNo   int                    `json:"version_no"`
	Status      string                 `json:"status" enum:"proposed,confirmed" doc:"The latest confirmed version counts"`
	PatientWish string                 `json:"patient_wish"`
	Goals       []schema.TreatmentGoal `json:"goals"`
	RecordedBy  care.AccountRef        `json:"recorded_by"`
	RecordedAt  time.Time              `json:"recorded_at"`
}

func toGoalsDTO(goals *ent.TreatmentGoals) TreatmentGoalsDTO {
	return TreatmentGoalsDTO{
		ID: goals.ID, VersionNo: goals.VersionNo, Status: string(goals.Status), PatientWish: goals.PatientWish, Goals: goals.Goals,
		RecordedBy: care.ToAccountRef(goals.Edges.Creator), RecordedAt: goals.RecordedAt,
	}
}

type goalVersionsBody struct {
	TreatmentGoals []TreatmentGoalsDTO `json:"treatment_goals" doc:"Newest first"`
}

func (f *Feature) listGoals(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[goalVersionsBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID, viewers...)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	versions, err := f.DB.TreatmentGoals.Query().Where(treatmentgoals.EpisodeIDEQ(in.ID)).
		Order(ent.Desc(treatmentgoals.FieldVersionNo)).WithCreator().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TreatmentGoalsDTO, len(versions))
	for i, version := range versions {
		out[i] = toGoalsDTO(version)
	}
	return rest.OK(goalVersionsBody{out})
}

type GoalInput struct {
	Activity string `json:"activity" minLength:"1" pattern:"\\S" maxLength:"500" doc:"What the patient should be able to do"`
	Measure  string `json:"measure" minLength:"1" pattern:"\\S" maxLength:"500" doc:"How to tell that they can"`
	ReviewOn string `json:"review_on" format:"date"`
}

type GoalsInput struct {
	rest.ID
	Body struct {
		ClientKey   uuid.UUID   `json:"client_key"`
		PatientWish string      `json:"patient_wish" minLength:"1" pattern:"\\S" maxLength:"2000" doc:"In the words of the patient or whoever decides for them"`
		Goals       []GoalInput `json:"goals" minItems:"1" maxItems:"10"`
	}
}

type goalsBody struct {
	TreatmentGoals TreatmentGoalsDTO `json:"treatment_goals"`
}

func (f *Feature) setGoals(ctx context.Context, acc *ent.Account, in *GoalsInput) (*rest.Body[goalsBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.VisitsManage},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.VisitsManage})
	if err != nil {
		return nil, err
	}
	for i, goal := range in.Body.Goals {
		if care.ParseDay(goal.ReviewOn).Before(f.Today()) {
			return nil, rest.Invalid(fmt.Sprintf("goals[%d].review_on", i), "Ngày xem lại không được ở trong quá khứ.")
		}
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "treatment_goals.record", func(db *ent.Client) (uuid.UUID, error) {
		return f.storeGoals(ctx, db, actor, cs, in)
	})
	if err != nil {
		return nil, err
	}
	stored, err := f.DB.TreatmentGoals.Query().Where(treatmentgoals.IDEQ(id)).WithCreator().Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(goalsBody{toGoalsDTO(stored)})
}

func (f *Feature) storeGoals(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *GoalsInput,
) (uuid.UUID, error) {
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	if err := cs.RequireOpen(); err != nil {
		return uuid.Nil, err
	}
	isCovering := actor.Is(care.CoveringDoctor)
	if !isCovering {
		examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
		if err != nil {
			return uuid.Nil, err
		}
		if examination == nil {
			return uuid.Nil, errNotExamined()
		}
	}

	earlier, err := db.TreatmentGoals.Query().Where(treatmentgoals.EpisodeIDEQ(cs.Episode.ID)).Count(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	goals := make([]schema.TreatmentGoal, len(in.Body.Goals))
	for i, goal := range in.Body.Goals {
		goals[i] = schema.TreatmentGoal{
			ID: uuid.New(), Activity: strings.TrimSpace(goal.Activity), Measure: strings.TrimSpace(goal.Measure), ReviewOn: goal.ReviewOn,
		}
	}
	status, action := treatmentgoals.StatusConfirmed, "treatment_goals.recorded"
	if isCovering {
		status, action = treatmentgoals.StatusProposed, "treatment_goals.proposed"
	}
	stored, err := db.TreatmentGoals.Create().SetEpisodeID(cs.Episode.ID).SetVersionNo(earlier + 1).SetStatus(status).
		SetPatientWish(strings.TrimSpace(in.Body.PatientWish)).SetGoals(goals).
		SetCreatedBy(actor.Account.ID).SetRecordedAt(f.Now()).Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, action, "treatment_goals", stored.ID); err != nil || !isCovering {
		return stored.ID, err
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	return stored.ID, f.Tell(ctx, db, care.Notice{
		Type: "treatment_goals.proposed", Title: "Bác sĩ khám thay đề nghị mục tiêu",
		Body: "Có mục tiêu điều trị cần bạn xem. Mở ứng dụng để xem.",
	}, doctor)
}
