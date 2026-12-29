package exercises

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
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
	techniques, err := db.Technique.Query().All(ctx)
	if err != nil {
		return nil, err
	}
	idOf := map[string]uuid.UUID{}
	for _, t := range techniques {
		idOf[t.Code] = t.ID
	}

	fits := map[uuid.UUID]care.ExerciseFit{}
	for _, t := range techniques {
		if !t.IsActive {
			continue
		}
		r, hasRule := ruleOf(t.Code)
		if !hasRule {
			fits[t.ID] = fitWithoutRule()
			continue
		}
		var before []uuid.UUID
		for _, code := range r.after {
			if id, isOffered := idOf[code]; isOffered {
				before = append(before, id)
			}
		}
		fits[t.ID] = onEveryLimb(r.fit(examined), func(fit care.ExerciseFit) care.ExerciseFit {
			fit.After = before
			return fit
		})
	}
	return fits, nil
}

func onEveryLimb(fit care.ExerciseFit, change func(care.ExerciseFit) care.ExerciseFit) care.ExerciseFit {
	for limb, at := range fit.Regions {
		fit.Regions[limb] = change(at)
	}
	return change(fit)
}
