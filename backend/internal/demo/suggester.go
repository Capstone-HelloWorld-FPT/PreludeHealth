package demo

import (
	"context"

	"preludehealth/backend/internal/platform/care"
)

const suggesterModel = "demo/first-of-each-step"

type Suggester struct{}

func (Suggester) Model() string { return suggesterModel }

func (Suggester) Suggest(_ context.Context, request care.SuggestionRequest) ([]care.SuggestedExercise, error) {
	var picked []care.SuggestedExercise
	isStepTaken := map[int]bool{}
	for _, offered := range request.Exercises {
		if isStepTaken[offered.Step] || len(offered.Passages) == 0 {
			continue
		}
		isStepTaken[offered.Step] = true
		picked = append(picked, care.SuggestedExercise{
			ProcedureNumber: offered.ProcedureNumber,
			BodyRegion:      offered.BodyRegion,
			PassageNumbers:  []int{offered.Passages[0].Number},
			Reason:          "Dữ liệu demo: bài đầu tiên của bước này, không phải gợi ý của AI.",
		})
	}
	return picked, nil
}
