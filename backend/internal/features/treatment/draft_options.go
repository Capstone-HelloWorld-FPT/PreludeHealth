package treatment

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/features/guidelines"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type OptionDTO struct {
	TechniqueID     uuid.UUID  `json:"technique_id"`
	BodyRegion      string     `json:"body_region" doc:"The limb; empty when the exercise isn't about one"`
	Name            string     `json:"name" doc:"With the limb"`
	ProcedureNumber string     `json:"procedure_number" doc:"Empty for an exercise the guideline's table doesn't cover"`
	Skill           string     `json:"skill" enum:"physical,occupational,speech"`
	Reference       string     `json:"reference"`
	UsualTime       string     `json:"usual_time"`
	Group           string     `json:"group" enum:"suitable,caution,missing_data,not_yet,locked"`
	Reasons         []string   `json:"reasons" doc:"Those that decided the group"`
	Causes          []CauseDTO `json:"causes" doc:"Everything in the examination that stands against it, the strictest kind first"`
	NotStated       []string   `json:"not_stated" doc:"Which of locks and cautions the guideline leaves blank"`

	NeedsSelfCheck bool        `json:"needs_self_check" doc:"No rule covers it, so the doctor checks by hand what stands against it"`
	Prerequisites  []uuid.UUID `json:"prerequisites" doc:"The techniques that come right before it"`
	Step           int         `json:"step" doc:"Where it comes among the others, from 1"`
	HasOrderBasis  bool        `json:"has_order_basis" doc:"False when the guideline doesn't place it among the others"`
}

type CauseDTO struct {
	Kind       string `json:"kind" enum:"lock,not_yet,missing,caution"`
	Reason     string `json:"reason"`
	FactorCode string `json:"factor_code"`
	BodyRegion string `json:"body_region"`
	Value      string `json:"value" doc:"The answer in the examination, or unknown"`
	Grade      *int   `json:"grade"`
}

type optionsBody struct {
	Blocked *string     `json:"blocked" doc:"Why no roadmap may be drafted now, or null: everything in missing"`
	Missing []DraftGap  `json:"missing" doc:"What to settle before drafting"`
	Options []OptionDTO `json:"options" doc:"Every exercise in use, those that suit the patient first, each group in the suggested order"`

	CarriedItems []ItemDTO `json:"carried_items" doc:"What the doctor wrote in a draft that has become outdated since, as far as it may still be used"`
}

var groupOrder = []care.FitGroup{care.FitSuitable, care.FitCaution, care.FitMissingData, care.FitNotYet, care.FitLocked}

// options groups the exercises by the latest examination.
func (f *Feature) options(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[optionsBody], error) {
	actor, cs, err := f.openDraftEpisode(ctx, acc, in.ID)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	missing, err := missingForDraft(ctx, f.DB, cs)
	if err != nil {
		return nil, err
	}
	out := optionsBody{Missing: missing, Options: []OptionDTO{}, CarriedItems: []ItemDTO{}}
	if len(missing) > 0 {
		blocked := messageOf(missing)
		out.Blocked = &blocked
	}
	examination, err := care.LatestExamination(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	if examination == nil {
		return rest.OK(out)
	}
	fits, err := f.ExerciseFits.For(ctx, f.DB, examination.ID)
	if err != nil {
		return nil, err
	}
	if out.Options, err = groupedOptions(ctx, f.DB, fits); err != nil {
		return nil, err
	}
	if out.CarriedItems, err = f.carriedItems(ctx, in.ID, fits); err != nil {
		return nil, err
	}
	return rest.OK(out)
}

func groupedOptions(ctx context.Context, db *ent.Client, fits map[uuid.UUID]care.ExerciseFit) ([]OptionDTO, error) {
	inUse, err := db.Technique.Query().Where(technique.IsActiveEQ(true)).Order(ent.Asc(technique.FieldCode)).All(ctx)
	if err != nil {
		return nil, err
	}
	order := orderOfFits(fits)
	options := []OptionDTO{}
	for _, t := range inUse {
		for _, option := range optionsOf(t, fits[t.ID]) {
			option.Step, option.HasOrderBasis = order.step(t.ID), order.hasBasis(t.ID)
			options = append(options, option)
		}
	}
	slices.SortStableFunc(options, func(a, b OptionDTO) int {
		byGroup := slices.Index(groupOrder, care.FitGroup(a.Group)) - slices.Index(groupOrder, care.FitGroup(b.Group))
		switch {
		case byGroup != 0:
			return byGroup
		case a.HasOrderBasis != b.HasOrderBasis && a.HasOrderBasis:
			return -1
		case a.HasOrderBasis != b.HasOrderBasis:
			return 1
		default:
			return a.Step - b.Step
		}
	})
	return options, nil
}

func toGroupedExercises(options []OptionDTO) []schema.GroupedExercise {
	grouped := make([]schema.GroupedExercise, len(options))
	for i, option := range options {
		grouped[i] = schema.GroupedExercise{
			TechniqueID: option.TechniqueID, BodyRegion: option.BodyRegion, Name: option.Name,
			ProcedureNumber: option.ProcedureNumber, Group: option.Group, Reasons: option.Reasons, NotStated: option.NotStated,
			Prerequisites: option.Prerequisites, Step: option.Step, HasOrderBasis: option.HasOrderBasis,
		}
	}
	return grouped
}

func optionsOf(t *ent.Technique, fit care.ExerciseFit) []OptionDTO {
	if len(fit.Regions) == 0 {
		return []OptionDTO{toOption(t, "", fit)}
	}
	var options []OptionDTO
	for _, limb := range care.Limbs {
		if onLimb, isDoneThere := fit.Regions[limb]; isDoneThere {
			options = append(options, toOption(t, limb, onLimb))
		}
	}
	return options
}

func toOption(t *ent.Technique, bodyRegion string, fit care.ExerciseFit) OptionDTO {
	option := OptionDTO{
		TechniqueID: t.ID, BodyRegion: bodyRegion, Name: titleOn(t.Name, bodyRegion), Skill: string(t.Skill),
		Reference: t.Reference, UsualTime: t.UsualTime, Group: string(cmp.Or(fit.Group, care.FitMissingData)),
		Reasons: append([]string{}, fit.Reasons...), Causes: make([]CauseDTO, len(fit.Causes)),
		NotStated: append([]string{}, fit.NotStated...), NeedsSelfCheck: fit.NeedsSelfCheck,
		Prerequisites: append([]uuid.UUID{}, fit.After...),
	}
	if !fit.NeedsSelfCheck {
		option.ProcedureNumber = t.Code
	}
	for i, cause := range fit.Causes {
		option.Causes[i] = CauseDTO{
			Kind: string(cause.Kind), Reason: cause.Reason, FactorCode: cause.FactorCode, BodyRegion: cause.BodyRegion,
			Value: cause.Value, Grade: cause.Grade,
		}
	}
	return option
}

type SourcesInput struct {
	rest.ID
	TechniqueIDs []uuid.UUID `query:"technique_ids" required:"true" maxItems:"12"`
}

type SourceDTO struct {
	TechniqueID uuid.UUID     `json:"technique_id"`
	Citations   []CitationDTO `json:"citations" doc:"Passages of guidelines in force that name the exercise"`
}

type sourcesBody struct {
	Sources []SourceDTO `json:"sources"`
}

// sources looks the exercises up in the guidelines. Only their names leave this server, nothing about the patient.
func (f *Feature) sources(ctx context.Context, acc *ent.Account, in *SourcesInput) (*rest.Body[sourcesBody], error) {
	if _, _, err := f.openDraftEpisode(ctx, acc, in.ID.ID); err != nil {
		return nil, err
	}
	if f.Library == nil {
		return nil, rest.NotConnected("tìm kiếm hướng dẫn chuyên môn")
	}
	techniques, err := f.DB.Technique.Query().Where(technique.IDIn(in.TechniqueIDs...)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := []SourceDTO{}
	for _, t := range techniques {
		found, err := f.passagesNaming(ctx, t.Name)
		if err != nil {
			return nil, err
		}
		source := SourceDTO{TechniqueID: t.ID, Citations: []CitationDTO{}}
		for _, passage := range found {
			page := passage.FirstPage
			source.Citations = append(source.Citations, CitationDTO{
				IsInForce: true,
				PassageID: passage.ChunkID, DocumentTitle: passage.Title, DocumentNumber: passage.DocumentNumber,
				Heading: passage.Heading, Quote: quoteOf(passage.Content), Page: &page,
			})
		}
		out = append(out, source)
	}
	return rest.OK(sourcesBody{out})
}

func (f *Feature) passagesNaming(ctx context.Context, techniqueName string) ([]guidelines.Passage, error) {
	found, err := f.Library.Search(ctx, "Kỹ thuật "+techniqueName)
	if err != nil {
		return nil, err
	}
	var naming []guidelines.Passage
	name := strings.ToLower(techniqueName)
	for _, passage := range found {
		text := strings.ToLower(passage.Heading + "\n" + passage.Content)
		if len(naming) < 2 && strings.Contains(text, name) {
			naming = append(naming, passage)
		}
	}
	return naming, nil
}

// quoteOf keeps enough of a passage to recognise it.
func quoteOf(content string) string {
	runes := []rune(strings.TrimSpace(content))
	if len(runes) <= 600 {
		return string(runes)
	}
	return string(runes[:600]) + "…"
}
