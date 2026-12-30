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
	offered := byCode(techniques)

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
		fit := r.fit(examined)
		if !isApprovedAt(t, r.version) {
			fit = onEveryLimb(fit, awaitingReview)
		}
		var before []uuid.UUID
		for _, code := range r.after {
			if prerequisite, isOffered := offered[code]; isOffered {
				before = append(before, prerequisite.ID)
			}
		}
		fits[t.ID] = onEveryLimb(fit, func(fit care.ExerciseFit) care.ExerciseFit {
			fit.After = before
			return fit
		})
	}
	return fits, nil
}

func awaitingReview(fit care.ExerciseFit) care.ExerciseFit {
	if fit.Group == care.FitLocked || fit.Group == care.FitNotYet {
		return fit
	}
	pending := care.FitCause{
		Kind: care.CauseMissing, Value: care.UnknownValue,
		Reason: "Quy tắc của bài này đã đổi, đang chờ Trưởng khoa duyệt lại.",
	}
	held := grouped(append([]care.FitCause{pending}, fit.Causes...))
	held.Regions, held.NotStated = fit.Regions, fit.NotStated
	return held
}

func onEveryLimb(fit care.ExerciseFit, change func(care.ExerciseFit) care.ExerciseFit) care.ExerciseFit {
	for limb, at := range fit.Regions {
		fit.Regions[limb] = change(at)
	}
	return change(fit)
}
