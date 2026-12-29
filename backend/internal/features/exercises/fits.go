package exercises

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/platform/care"
)

// Fits is care.ExerciseFits on the fixed rules.
type Fits struct{}

var _ care.ExerciseFits = Fits{}

func (Fits) For(ctx context.Context, db *ent.Client, examinationID uuid.UUID) (map[uuid.UUID]care.ExerciseFit, error) {
	examination, err := db.ClinicalRecord.Get(ctx, examinationID)
	if err != nil {
		return nil, err
	}
	examined, err := readState(ctx, db, examination)
	if err != nil {
		return nil, err
	}
	inUse, err := db.Technique.Query().Where(technique.IsActiveEQ(true)).All(ctx)
	if err != nil {
		return nil, err
	}

	fits := make(map[uuid.UUID]care.ExerciseFit, len(inUse))
	for _, t := range inUse {
		if place := placeOf(t.Code); place < len(rules) {
			fits[t.ID] = rules[place].fit(examined)
		} else {
			fits[t.ID] = fitWithoutRule()
		}
	}
	return fits, nil
}
