package settings

import (
	"strings"
	"testing"
)

func TestEveryPresetIsAValueTheSettingAccepts(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range All {
		if seen[d.Key] {
			t.Errorf("%s is listed twice", d.Key)
		}
		seen[d.Key] = true
		if (d.Preset == nil) != (d.Effect == EffectMustSet) {
			t.Errorf("%s: a preset doesn't go with the effect %s", d.Key, d.Effect)
		}
		preset := d.Preset
		if number, ok := preset.(int); ok {
			// JSON has only one kind of number.
			preset = float64(number)
			if d.Kind == Clinical && d.Effect != EffectSuggested {
				t.Errorf("%s: a clinical number never applies by itself", d.Key)
			}
		}
		if preset == nil {
			continue
		}
		if problem := d.Problem(preset); problem != "" {
			t.Errorf("%s: %s", d.Key, problem)
		}
	}
}

func TestNoBloodPressureOrPulseLimitIsEverSuggested(t *testing.T) {
	count := 0
	for _, d := range All {
		if !strings.HasPrefix(d.Key, "training_") {
			continue
		}
		count++
		if d.Effect != EffectMustSet || d.Preset != nil {
			t.Errorf("%s: only the clinic may fill it in", d.Key)
		}
	}
	if count != 5 {
		t.Errorf("found %d limits instead of 5", count)
	}
}
