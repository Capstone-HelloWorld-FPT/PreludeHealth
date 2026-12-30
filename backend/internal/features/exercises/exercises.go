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
	ID              uuid.UUID        `json:"id"`
	Code            string           `json:"code"`
	Name            string           `json:"name"`
	Skill           string           `json:"skill" enum:"physical,occupational,speech"`
	Reference       string           `json:"reference"`
	UsualTime       string           `json:"usual_time"`
	IsActive        bool             `json:"is_active" doc:"Only an approved exercise can be part of a roadmap"`
	Locks           []string         `json:"locks" doc:"What rules it out"`
	TooEarly        []string         `json:"too_early" doc:"What it has to wait for"`
	Cautions        []string         `json:"cautions" doc:"What needs the doctor's safety note"`
	ReviewedBy      *care.AccountRef `json:"reviewed_by"`
	ReviewedByTitle *care.Title      `json:"reviewed_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
	ReviewedAt      *time.Time       `json:"reviewed_at"`

	ProcedureNumber string            `json:"procedure_number" doc:"Empty for an exercise the guideline's table doesn't cover"`
	BodyRegions     []string          `json:"body_regions" doc:"The limbs it is done on, one at a time; empty when it isn't about one"`
	NotStated       []string          `json:"not_stated" doc:"Which of locks and cautions the guideline leaves blank"`
	Prerequisites   []PrerequisiteDTO `json:"prerequisites" doc:"The exercises that come before it"`
	RulesVersion    int               `json:"rules_version" doc:"Send it back when approving"`
	NeedsNewReview  bool              `json:"needs_new_review" doc:"The rules changed since it was approved"`
}

type PrerequisiteDTO struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

func toDTO(t *ent.Technique, offered map[string]*ent.Technique) ExerciseDTO {
	dto := ExerciseDTO{
		ID: t.ID, Code: t.Code, Name: t.Name, Skill: string(t.Skill), Reference: t.Reference, UsualTime: t.UsualTime,
		IsActive: t.IsActive, Locks: []string{}, TooEarly: []string{}, Cautions: []string{}, ReviewedAt: t.ReviewedAt,
		BodyRegions: []string{}, NotStated: []string{}, Prerequisites: []PrerequisiteDTO{},
	}
	if t.Edges.Reviewer != nil {
		ref := care.ToAccountRef(t.Edges.Reviewer)
		dto.ReviewedBy = &ref
	}
	r, hasRule := ruleOf(t.Code)
	if !hasRule {
		return dto
	}
	dto.Locks, dto.TooEarly, dto.Cautions = reasonsOf(r.locks), reasonsOf(r.notYet), reasonsOf(r.cautions)
	dto.ProcedureNumber, dto.RulesVersion = r.code, r.version
	dto.BodyRegions = append(dto.BodyRegions, r.limbs...)
	dto.NotStated = append(dto.NotStated, r.notStated...)
	dto.NeedsNewReview = t.IsActive && !isApprovedAt(t, r.version)
	for _, code := range r.after {
		if before, isOffered := offered[code]; isOffered {
			dto.Prerequisites = append(dto.Prerequisites, PrerequisiteDTO{ID: before.ID, Code: before.Code, Name: before.Name})
		}
	}
	return dto
}

func byCode(techniques []*ent.Technique) map[string]*ent.Technique {
	offered := map[string]*ent.Technique{}
	for _, t := range techniques {
		offered[t.Code] = t
	}
	return offered
}

func RulesVersion(code string) int {
	r, _ := ruleOf(code)
	return r.version
}

func isApprovedAt(t *ent.Technique, version int) bool {
	return t.ApprovedRulesVersion != nil && *t.ApprovedRulesVersion == version
}

var reviewerTitles = []care.TitleRule{
	{Permission: rbac.ComplaintsClinicalAnswer, Title: care.TitleHead},
	{Permission: rbac.RoadmapsApprove, Title: care.TitleDoctor},
}

func (f *Feature) titleReviewers(ctx context.Context, list []ExerciseDTO) error {
	titles := f.Titles()
	for i := range list {
		if list[i].ReviewedBy == nil {
			continue
		}
		title, err := titles.Of(ctx, &list[i].ReviewedBy.ID, reviewerTitles...)
		if err != nil {
			return err
		}
		list[i].ReviewedByTitle = title
	}
	return nil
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
	offered := byCode(rows)
	for i, t := range rows {
		out[i] = toDTO(t, offered)
	}
	if err := f.titleReviewers(ctx, out); err != nil {
		return nil, err
	}
	return rest.OK(exercisesBody{out})
}

type ReviewInput struct {
	rest.ID
	Body struct {
		Approved     bool `json:"approved"`
		RulesVersion int  `json:"rules_version,omitempty" doc:"The version of the rules that was read. Needed to approve"`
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
		version := RulesVersion(t.Code)
		if in.Body.Approved && in.Body.RulesVersion != version {
			return rest.Refuse("wrong_state", "Quy tắc đã đổi. Hãy tải lại trang rồi xem lại.")
		}
		isApprovedAnew := in.Body.Approved && !isApprovedAt(t, version)
		if t.IsActive != in.Body.Approved || isApprovedAnew {
			action := "exercise.approved"
			update := t.Update().SetIsActive(in.Body.Approved).SetReviewedBy(acc.ID).SetReviewedAt(f.Now())
			if in.Body.Approved {
				update.SetApprovedRulesVersion(version)
			} else {
				action = "exercise.withdrawn"
			}
			t, err = update.Save(ctx)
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
		techniques, err := db.Technique.Query().All(ctx)
		if err != nil {
			return err
		}
		reviewed = toDTO(t, byCode(techniques))
		return nil
	})
	if err != nil {
		return nil, err
	}
	titled := []ExerciseDTO{reviewed}
	if err := f.titleReviewers(ctx, titled); err != nil {
		return nil, err
	}
	return rest.OK(exerciseBody{titled[0]})
}
