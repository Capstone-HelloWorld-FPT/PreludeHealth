package care

import "context"

type Suggester interface {
	Model() string
	Suggest(ctx context.Context, request SuggestionRequest) ([]SuggestedExercise, error)
}

type SuggestionRequest struct {
	ClinicalStage string            `json:"clinical_stage"`
	TimeStage     string            `json:"time_stage"`
	StrokeType    string            `json:"stroke_type"`
	AffectedSide  string            `json:"affected_side"`
	Exercises     []OfferedExercise `json:"exercises"`
}

type OfferedExercise struct {
	ProcedureNumber string           `json:"procedure_number"`
	BodyRegion      string           `json:"body_region"`
	Name            string           `json:"name"`
	Step            int              `json:"step"`
	Passages        []OfferedPassage `json:"passages"`
}

type OfferedPassage struct {
	Number  int    `json:"number"`
	Content string `json:"content"`
}

type SuggestedExercise struct {
	ProcedureNumber string
	BodyRegion      string
	PassageNumbers  []int
	Reason          string
}
