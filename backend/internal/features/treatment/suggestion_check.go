package treatment

import (
	"slices"
	"strings"

	"preludehealth/backend/ent/schema"
	"preludehealth/backend/internal/platform/care"
)

const (
	maxDraftItems       = 30
	maxSuggestionReason = 500
	outsideOfferName    = "Bài ngoài danh sách"
)

const (
	droppedNotOffered = "not_offered"
	droppedRepeated   = "repeated"
	droppedNoCitation = "no_citation"
	droppedTooMany    = "too_many"
)

type suggestion struct {
	item   ItemInput
	reason string
}

func (offer suggestionOffer) check(answered []care.SuggestedExercise) ([]suggestion, []schema.DroppedSuggestion) {
	accepted := map[int]suggestion{}
	dropped := []schema.DroppedSuggestion{}
	drop := func(name, reason string) {
		entry := schema.DroppedSuggestion{Name: name, Reason: reason}
		if !slices.Contains(dropped, entry) {
			dropped = append(dropped, entry)
		}
	}

	for _, answer := range answered {
		position := slices.IndexFunc(offer.request.Exercises, func(offered care.OfferedExercise) bool {
			return offered.ProcedureNumber == answer.ProcedureNumber && offered.BodyRegion == answer.BodyRegion
		})
		if position < 0 {
			drop(outsideOfferName, droppedNotOffered)
			continue
		}
		offered := offer.request.Exercises[position]
		if _, isAccepted := accepted[position]; isAccepted {
			drop(offered.Name, droppedRepeated)
			continue
		}
		cited := offer.citedAmong(offered, answer.PassageNumbers)
		switch {
		case len(cited) == 0:
			drop(offered.Name, droppedNoCitation)
		case len(accepted) == maxDraftItems:
			drop(offered.Name, droppedTooMany)
		default:
			item := ItemInput{TechniqueID: offer.techniqueIDs[position], BodyRegion: offered.BodyRegion, PassageIDs: cited}
			accepted[position] = suggestion{item: item, reason: shortened(answer.Reason)}
		}
	}

	inOfferedOrder := []suggestion{}
	for position := range offer.request.Exercises {
		if kept, isAccepted := accepted[position]; isAccepted {
			inOfferedOrder = append(inOfferedOrder, kept)
		}
	}
	return inOfferedOrder, dropped
}

func (offer suggestionOffer) citedAmong(offered care.OfferedExercise, numbers []int) []int64 {
	var cited []int64
	for _, passage := range offered.Passages {
		if slices.Contains(numbers, passage.Number) {
			cited = append(cited, offer.passageIDs[passage.Number])
		}
	}
	return cited
}

func shortened(reason string) string {
	runes := []rune(strings.TrimSpace(reason))
	if len(runes) > maxSuggestionReason {
		runes = runes[:maxSuggestionReason]
	}
	return string(runes)
}
