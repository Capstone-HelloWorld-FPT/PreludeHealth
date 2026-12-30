package treatment

import (
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
)

type suggestionCandidate struct {
	option   OptionDTO
	passages []*ent.GuidelineChunk
}

type suggestionOffer struct {
	request      care.SuggestionRequest
	techniqueIDs []uuid.UUID
	passageIDs   map[int]int64
}

func offerOf(
	examination *ent.ClinicalRecord,
	clinicalStage stageassessment.ClinicalStage,
	timeStage *stageassessment.TimeStage,
	candidates []suggestionCandidate,
) suggestionOffer {
	offer := suggestionOffer{
		request: care.SuggestionRequest{
			ClinicalStage: string(clinicalStage),
			TimeStage:     string(care.Or0(timeStage)),
			StrokeType:    string(care.Or0(examination.StrokeType)),
			AffectedSide:  string(care.Or0(examination.AffectedSide)),
			Exercises:     []care.OfferedExercise{},
		},
		passageIDs: map[int]int64{},
	}
	numberOfPassage := map[int64]int{}

	for _, candidate := range candidates {
		if len(candidate.passages) == 0 {
			continue
		}
		exercise := care.OfferedExercise{
			ProcedureNumber: candidate.option.ProcedureNumber,
			BodyRegion:      candidate.option.BodyRegion,
			Name:            candidate.option.Name,
			Step:            candidate.option.Step,
		}
		for _, passage := range candidate.passages {
			number, isNumbered := numberOfPassage[passage.ID]
			if !isNumbered {
				number = len(numberOfPassage) + 1
				numberOfPassage[passage.ID] = number
				offer.passageIDs[number] = passage.ID
			}
			sent := care.OfferedPassage{Number: number, Content: passage.Content}
			exercise.Passages = append(exercise.Passages, sent)
		}
		offer.request.Exercises = append(offer.request.Exercises, exercise)
		offer.techniqueIDs = append(offer.techniqueIDs, candidate.option.TechniqueID)
	}
	return offer
}
