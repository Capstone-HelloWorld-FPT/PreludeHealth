package treatment

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/rest"
)

const (
	suggestionWait     = 45 * time.Second
	suggestDraftAction = "roadmap.suggest"
)

type SuggestionInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
	}
}

type suggestionGround struct {
	examination *ent.ClinicalRecord
	suitable    []OptionDTO
	model       string
}

func (ground suggestionGround) stillSuits(kept []suggestion) bool {
	return !slices.ContainsFunc(kept, func(it suggestion) bool {
		return !slices.ContainsFunc(ground.suitable, func(option OptionDTO) bool {
			return option.TechniqueID == it.item.TechniqueID && option.BodyRegion == it.item.BodyRegion
		})
	})
}

func (f *Feature) suggest(ctx context.Context, acc *ent.Account, in *SuggestionInput) (*rest.Body[roadmapBody], error) {
	actor, cs, err := f.openDraftEpisode(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	earlier, isReplayed, err := f.Replayed(ctx, acc.ID, in.Body.ClientKey, suggestDraftAction)
	if err != nil {
		return nil, err
	}
	if isReplayed {
		return f.showRoadmap(ctx, actor, earlier)
	}

	ground, err := f.groundForSuggestion(ctx, f.DB, cs)
	if err != nil {
		return nil, err
	}
	offer, err := f.offerFor(ctx, ground)
	if err != nil {
		return nil, err
	}
	if len(offer.request.Exercises) == 0 {
		message := "Chưa có đoạn hướng dẫn nào cho các bài Phù hợp nên AI không gợi ý được. Hãy lập lộ trình bằng tay."
		return nil, rest.Refuse("no_usable_suggestion", message)
	}

	answered, err := f.askAI(ctx, actor, cs, ground.model, offer.request)
	if err != nil {
		return nil, err
	}
	kept, dropped := offer.check(answered)
	if len(kept) == 0 {
		return nil, rest.Refuse("no_usable_suggestion", "AI không đưa ra bài nào có căn cứ. Hãy lập lộ trình bằng tay.")
	}

	actor, cs, err = f.openDraftEpisode(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, suggestDraftAction, func(db *ent.Client) (uuid.UUID, error) {
		return f.storeSuggestion(ctx, db, actor, cs, ground.examination.ID, kept, dropped)
	})
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, actor, id)
}

func (f *Feature) groundForSuggestion(ctx context.Context, db *ent.Client, cs *care.Case) (suggestionGround, error) {
	var ground suggestionGround
	if err := mayDraft(ctx, db, cs); err != nil {
		return ground, err
	}
	if err := requireNoDraft(ctx, db, cs.Episode.ID); err != nil {
		return ground, err
	}
	examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return ground, err
	}
	fits, err := f.ExerciseFits.For(ctx, db, examination.ID)
	if err != nil {
		return ground, err
	}
	options, err := groupedOptions(ctx, db, fits)
	if err != nil {
		return ground, err
	}
	suitable := slices.DeleteFunc(options, func(option OptionDTO) bool {
		return care.FitGroup(option.Group) != care.FitSuitable
	})
	if len(suitable) == 0 {
		return ground, rest.Refuse("no_suitable_exercise", "Không có bài nào ở nhóm Phù hợp. Hãy lập lộ trình bằng tay.")
	}

	if err := f.requireAgreementToSuggestions(ctx, db, cs.Patient.ID); err != nil {
		return ground, err
	}
	model := f.Suggester.Model()
	if !f.MayCallAI(model) {
		return ground, errAIUnavailable()
	}
	return suggestionGround{examination: examination, suitable: suitable, model: model}, nil
}

func (f *Feature) requireAgreementToSuggestions(ctx context.Context, db *ent.Client, patientID uuid.UUID) error {
	agreed, err := f.Consents.Agrees(ctx, db, patientID, care.AISuggestionsPurpose)
	if err != nil {
		slog.WarnContext(ctx, "could not ask whether AI suggestions were agreed to", "err", err)
	}
	if err != nil || !agreed {
		return rest.Refuse("ai_not_agreed", "Người bệnh chưa đồng ý cho AI gợi ý bài tập. Hãy lập lộ trình bằng tay.")
	}
	return nil
}

func errAIUnavailable() error {
	return rest.Refuse("ai_unavailable", "AI chưa dùng được hoặc trả lời quá lâu. Hãy lập lộ trình bằng tay.")
}

func (f *Feature) askAI(
	ctx context.Context, actor care.Actor, cs *care.Case, model string, request care.SuggestionRequest,
) ([]care.SuggestedExercise, error) {
	provider := config.ProviderOf(model)
	details := map[string]any{"provider": provider, "model": model}
	err := f.LogWith(ctx, f.DB, actor, cs, "roadmap.ai_requested", "treatment_episode", cs.Episode.ID, details)
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "calling an AI model", "provider", provider, "model", model)

	waiting, stopWaiting := context.WithTimeout(ctx, suggestionWait)
	defer stopWaiting()
	answered, err := f.Suggester.Suggest(waiting, request)
	if err != nil {
		slog.WarnContext(ctx, "the AI gave no suggestion", "provider", provider, "model", model, "err", err)
		return nil, errAIUnavailable()
	}
	return answered, nil
}

func (f *Feature) storeSuggestion(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, examinationID uuid.UUID,
	kept []suggestion, dropped []schema.DroppedSuggestion,
) (uuid.UUID, error) {
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	ground, err := f.groundForSuggestion(ctx, db, cs)
	if err != nil {
		return uuid.Nil, err
	}
	isSameGround := ground.examination.ID == examinationID && ground.stillSuits(kept)
	if !isSameGround {
		return uuid.Nil, rest.Refuse("examination_changed", "Hồ sơ khám vừa thay đổi. Hãy thử lại.")
	}
	if err := f.requireStillInForce(ctx, db, kept); err != nil {
		return uuid.Nil, err
	}

	draft, fits, err := f.startDraft(ctx, db, actor, cs)
	if err != nil {
		return uuid.Nil, err
	}
	update := draft.Update().SetSource(roadmapversion.SourceAi)
	if len(dropped) > 0 {
		update.SetDroppedSuggestions(dropped)
	}
	if draft, err = update.Save(ctx); err != nil {
		return uuid.Nil, err
	}

	items := make([]ItemInput, len(kept))
	suggested := suggestedByAI{}
	for i, it := range kept {
		items[i] = it.item
		suggested[exercise{it.item.TechniqueID, it.item.BodyRegion}] = textOrNil(it.reason)
	}
	return draft.ID, f.storeItems(ctx, db, draft, fits, items, suggested)
}
