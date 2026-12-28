package exercises

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalfinding"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/platform/care"
)

// condition is an answer of the examination, and what it means for the exercise.
type condition struct{ factor, answer, reason string }

// rule says when an exercise fits. An answer in locks rules it out, one in tooEarly means the patient isn't there yet,
// and one in cautions needs the doctor's note. A question the rule asks and nobody answered is missing data.
type rule struct {
	code                      string
	locks, tooEarly, cautions []condition
	notFlaccid                bool
}

var (
	fracture        = condition{"unhealed_fracture", "yes", "A fracture hasn't healed"}
	pressureDrops   = condition{"orthostatic_hypotension", "yes", "Blood pressure drops on standing"}
	weakArms        = condition{"arms_bear_weight", "no", "The arms can't bear weight"}
	cannotSit       = condition{"can_sit", "no", "Can't sit without help yet"}
	losesBalance    = condition{"keeps_balance", "no", "Doesn't keep their balance yet"}
	unstableHeart   = condition{"unstable_heart_disease", "yes", "Heart disease isn't stable"}
	followsNoOrders = condition{"follows_commands", "no", "Doesn't follow instructions yet"}
)

// rules follow Bộ Y tế's decision 3553/QĐ-BYT, in the order the exercises build on each other. It doesn't mention
// fractures for the standing ones, or a drop in blood pressure for the walking ones (32 and 42): those two are ours. A clinician still has to approve each exercise.
var rules = []rule{
	{code: "34", locks: []condition{fracture}, cautions: []condition{followsNoOrders}},
	{code: "35", locks: []condition{fracture}, cautions: []condition{followsNoOrders}},
	{code: "36", locks: []condition{pressureDrops}, cautions: []condition{losesBalance, followsNoOrders, fracture}},
	{code: "37", locks: []condition{pressureDrops}, cautions: []condition{followsNoOrders, fracture}},
	{code: "32", tooEarly: []condition{cannotSit, losesBalance, unstableHeart, pressureDrops}, cautions: []condition{fracture}, notFlaccid: true},
	{code: "42", locks: []condition{weakArms}, tooEarly: []condition{pressureDrops}, cautions: []condition{losesBalance, followsNoOrders, fracture}},
}

// placeOf puts exercises without a rule last.
func placeOf(code string) int {
	i := slices.IndexFunc(rules, func(r rule) bool { return r.code == code })
	if i < 0 {
		return len(rules)
	}
	return i
}

// fit is the first group that applies, from the strictest on.
func (r rule) fit(answers map[string]string, stage string) care.ExerciseFit {
	matching := func(conditions []condition) []string {
		var reasons []string
		for _, c := range conditions {
			if answers[c.factor] == c.answer {
				reasons = append(reasons, c.reason)
			}
		}
		return reasons
	}
	if reasons := matching(r.locks); reasons != nil {
		return care.ExerciseFit{Group: care.FitLocked, Reasons: reasons}
	}
	if reasons := matching(r.tooEarly); reasons != nil {
		return care.ExerciseFit{Group: care.FitNotYet, Reasons: reasons}
	}
	for _, c := range slices.Concat(r.locks, r.tooEarly, r.cautions) {
		if answers[c.factor] == "" {
			return care.ExerciseFit{Group: care.FitMissingData, Reasons: []string{"The examination leaves a question open"}}
		}
	}
	reasons := matching(r.cautions)
	if r.notFlaccid && stage == "" {
		return care.ExerciseFit{Group: care.FitMissingData, Reasons: []string{"The clinical stage isn't confirmed"}}
	}
	if r.notFlaccid && stage == "flaccid" {
		reasons = append(reasons, "Still in the flaccid stage")
	}
	if reasons != nil {
		return care.ExerciseFit{Group: care.FitCaution, Reasons: reasons}
	}
	return care.ExerciseFit{Group: care.FitSuitable}
}

// Fits is care.ExerciseFits on the fixed rules.
type Fits struct{}

var _ care.ExerciseFits = Fits{}

func (Fits) For(ctx context.Context, db *ent.Client, examinationID uuid.UUID) (map[uuid.UUID]care.ExerciseFit, error) {
	examination, err := db.ClinicalRecord.Get(ctx, examinationID)
	if err != nil {
		return nil, err
	}
	findings, err := db.ClinicalFinding.Query().Where(clinicalfinding.ClinicalRecordIDEQ(examinationID)).All(ctx)
	if err != nil {
		return nil, err
	}
	answers := map[string]string{}
	for _, finding := range findings {
		answers[finding.FactorCode] = finding.Value
	}
	stage, err := care.ConfirmedStage(ctx, db, examination.EpisodeID)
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
			fits[t.ID] = rules[place].fit(answers, string(stage))
		} else {
			fits[t.ID] = care.ExerciseFit{Group: care.FitMissingData, Reasons: []string{"This exercise has no rules yet"}}
		}
	}
	return fits, nil
}
