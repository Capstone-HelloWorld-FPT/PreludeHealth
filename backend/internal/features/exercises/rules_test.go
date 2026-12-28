package exercises

import (
	"maps"
	"testing"

	"preludehealth/backend/internal/platform/care"
)

func TestTheStrictestGroupWinsAndNothingIsGuessed(t *testing.T) {
	well := map[string]string{
		"can_sit": "yes", "keeps_balance": "yes", "can_stand": "yes", "follows_commands": "yes", "arms_bear_weight": "yes",
		"orthostatic_hypotension": "no", "unstable_heart_disease": "no", "unhealed_fracture": "no",
	}
	but := func(changes ...string) map[string]string {
		answers := maps.Clone(well)
		for i := 0; i < len(changes); i += 2 {
			answers[changes[i]] = changes[i+1]
		}
		return answers
	}
	for _, r := range rules {
		if got := r.fit(well, "integration"); got.Group != care.FitSuitable {
			t.Errorf("%s doesn't suit somebody well: %v", r.code, got)
		}
		if got := r.fit(map[string]string{}, "integration"); got.Group != care.FitMissingData {
			t.Errorf("%s without answers is %v", r.code, got)
		}
	}
	for _, c := range []struct {
		name, code, stage string
		answers           map[string]string
		want              care.FitGroup
	}{
		{"a fracture rules out sitting up", "34", "spastic", but("unhealed_fracture", "yes"), care.FitLocked},
		{"a fracture asks for caution when standing", "37", "spastic", but("unhealed_fracture", "yes"), care.FitCaution},
		{"low pressure rules out standing up", "36", "spastic", but("orthostatic_hypotension", "yes"), care.FitLocked},
		{"a lock wins over a missing answer", "36", "spastic", map[string]string{"orthostatic_hypotension": "yes"}, care.FitLocked},
		{"an empty answer isn't no", "36", "spastic", but("orthostatic_hypotension", ""), care.FitMissingData},
		{"walking waits for balance", "32", "spastic", but("keeps_balance", "no"), care.FitNotYet},
		{"walking waits for a stable heart", "32", "spastic", but("unstable_heart_disease", "yes"), care.FitNotYet},
		{"walking in the flaccid stage", "32", "flaccid", well, care.FitCaution},
		{"walking without a stage", "32", "", well, care.FitMissingData},
		{"weak arms rule out a cane", "42", "spastic", but("arms_bear_weight", "no"), care.FitLocked},
	} {
		got := rules[placeOf(c.code)].fit(c.answers, c.stage)
		if got.Group != c.want || got.Group != care.FitSuitable && len(got.Reasons) == 0 {
			t.Errorf("%s: got %v, want %s", c.name, got, c.want)
		}
	}
}
