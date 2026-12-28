// Package exercises is the clinic's catalogue of exercises and the fixed rules that say whom each one suits.
package exercises

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	rest.Add(grp, "Exercises", "exercises-list", http.MethodGet, "/exercises", "List the exercises and their rules", 200, f.list)
	rest.Add(grp, "Exercises", "exercises-review", http.MethodPut, "/exercises/{id}/review", "Approve an exercise, or take it out of use", 200, f.review)
}

type ExerciseDTO struct {
	ID         uuid.UUID        `json:"id"`
	Code       string           `json:"code"`
	Name       string           `json:"name"`
	Skill      string           `json:"skill" enum:"physical,occupational,speech"`
	Reference  string           `json:"reference"`
	UsualTime  string           `json:"usual_time"`
	IsActive   bool             `json:"is_active" doc:"Only an approved exercise can be part of a roadmap"`
	Locks      []string         `json:"locks" doc:"What rules it out"`
	TooEarly   []string         `json:"too_early" doc:"What it has to wait for"`
	Cautions   []string         `json:"cautions" doc:"What needs the doctor's safety note"`
	ReviewedBy *care.AccountRef `json:"reviewed_by"`
	ReviewedAt *time.Time       `json:"reviewed_at"`
}

func reasonsOf(conditions []condition) []string {
	reasons := make([]string, len(conditions))
	for i, c := range conditions {
		reasons[i] = c.reason
	}
	return reasons
}

func toDTO(t *ent.Technique) ExerciseDTO {
	dto := ExerciseDTO{
		ID: t.ID, Code: t.Code, Name: t.Name, Skill: string(t.Skill), Reference: t.Reference, UsualTime: t.UsualTime,
		IsActive: t.IsActive, Locks: []string{}, TooEarly: []string{}, Cautions: []string{}, ReviewedAt: t.ReviewedAt,
	}
	if t.Edges.Reviewer != nil {
		ref := care.ToAccountRef(t.Edges.Reviewer)
		dto.ReviewedBy = &ref
	}
	if place := placeOf(t.Code); place < len(rules) {
		r := rules[place]
		dto.Locks, dto.TooEarly, dto.Cautions = reasonsOf(r.locks), reasonsOf(r.tooEarly), reasonsOf(r.cautions)
		if r.notFlaccid {
			dto.Cautions = append(dto.Cautions, "Vẫn còn ở giai đoạn liệt mềm")
		}
	}
	return dto
}

type exercisesBody struct {
	Exercises []ExerciseDTO `json:"exercises" doc:"In the order they build on each other"`
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[exercisesBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.RoadmapsView, rbac.RoadmapsViewAll, rbac.ClinicClinicalSettingsManage); err != nil {
		return nil, err
	}
	rows, err := f.DB.Technique.Query().WithReviewer().All(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b *ent.Technique) int {
		return cmp.Or(cmp.Compare(placeOf(a.Code), placeOf(b.Code)), cmp.Compare(a.Name, b.Name))
	})
	out := make([]ExerciseDTO, len(rows))
	for i, t := range rows {
		out[i] = toDTO(t)
	}
	return rest.OK(exercisesBody{out})
}

type ReviewInput struct {
	rest.ID
	Body struct {
		Approved bool `json:"approved"`
	}
}

type exerciseBody struct {
	Exercise ExerciseDTO `json:"exercise"`
}

// review keeps running roadmaps as they are: the next examination asks their doctors to look again.
func (f *Feature) review(ctx context.Context, acc *ent.Account, in *ReviewInput) (*rest.Body[exerciseBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicClinicalSettingsManage); err != nil {
		return nil, err
	}
	var reviewed ExerciseDTO
	err := f.InTx(ctx, func(db *ent.Client) error {
		t, err := db.Technique.Get(ctx, in.ID.ID)
		if err != nil {
			return err
		}
		if t.IsActive != in.Body.Approved {
			action := "exercise.approved"
			if !in.Body.Approved {
				action = "exercise.withdrawn"
			}
			t, err = t.Update().SetIsActive(in.Body.Approved).SetReviewedBy(acc.ID).SetReviewedAt(f.Now()).Save(ctx)
			if err != nil {
				return err
			}
			entry := audit.By(acc.ID, action).On("technique", t.ID)
			entry.OccurredAt = f.Now()
			if err := entry.Record(ctx, db); err != nil {
				return err
			}
		}
		if t.ReviewedBy != nil {
			if t.Edges.Reviewer, err = db.Account.Get(ctx, *t.ReviewedBy); err != nil {
				return err
			}
		}
		reviewed = toDTO(t)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(exerciseBody{reviewed})
}
