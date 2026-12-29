package exercises

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
)

func examinedAs(stage string, answers map[string]string) state {
	var findings []*ent.ClinicalFinding
	for key, value := range answers {
		if value == "" {
			continue
		}
		factor, region, hasRegion := strings.Cut(key, ":")
		finding := &ent.ClinicalFinding{FactorCode: factor, Value: value}
		if hasRegion {
			finding.BodyRegion = &region
		}
		if grade, err := strconv.Atoi(value); err == nil {
			finding.Value, finding.Grade = "graded", &grade
		}
		findings = append(findings, finding)
	}
	return newState(findings, stageassessment.ClinicalStage(stage))
}

var well = map[string]string{
	"can_sit": "yes", "keeps_balance": "yes", "follows_commands": "yes", "arms_bear_weight": "yes",
	"orthostatic_hypotension": "no", "unstable_heart_disease": "no", "unhealed_fracture": "no",
}

func but(changes ...string) map[string]string {
	answers := maps.Clone(well)
	for i := 0; i < len(changes); i += 2 {
		answers[changes[i]] = changes[i+1]
	}
	return answers
}

func ruleOf(code string) rule { return rules[placeOf(code)] }

func TestTheStrictestGroupWinsAndNothingIsGuessed(t *testing.T) {
	for _, r := range rules {
		if got := r.fit(examinedAs("integration", well)); got.Group != care.FitSuitable {
			t.Errorf("%s doesn't suit somebody well: %v", r.code, got)
		}
		if got := r.fit(examinedAs("integration", nil)); got.Group != care.FitMissingData {
			t.Errorf("%s without answers is %v", r.code, got)
		}
	}
	for _, c := range []struct {
		name, code, stage string
		answers           map[string]string
		want              care.FitGroup
	}{
		{"a fracture rules out sitting up", "34", "spastic", but("unhealed_fracture:spine", "yes", "unhealed_fracture", ""), care.FitLocked},
		{"a fracture asks for caution when standing", "37", "spastic", but("unhealed_fracture", "yes"), care.FitCaution},
		{"low pressure rules out standing up", "36", "spastic", but("orthostatic_hypotension", "yes"), care.FitLocked},
		{"a lock wins over not yet", "42", "spastic", but("arms_bear_weight", "no", "orthostatic_hypotension", "yes"), care.FitLocked},
		{"a lock wins over a missing answer", "36", "spastic", map[string]string{"orthostatic_hypotension": "yes"}, care.FitLocked},
		{"not yet wins over a missing answer", "32", "spastic", map[string]string{"orthostatic_hypotension": "yes"}, care.FitNotYet},
		{"an unanswered lock is missing data, also beside a caution", "36", "spastic", but("orthostatic_hypotension", "", "keeps_balance", "no"), care.FitMissingData},
		{"an unanswered caution is a caution", "36", "spastic", but("follows_commands", ""), care.FitCaution},
		{"walking waits for balance", "32", "spastic", but("keeps_balance", "no"), care.FitNotYet},
		{"walking waits for a stable heart", "32", "spastic", but("unstable_heart_disease", "yes"), care.FitNotYet},
		{"walking in the flaccid stage", "32", "flaccid", well, care.FitCaution},
		{"walking without a confirmed stage", "32", "", well, care.FitCaution},
		{"weak arms rule out a cane", "42", "spastic", but("arms_bear_weight", "no"), care.FitLocked},
	} {
		got := ruleOf(c.code).fit(examinedAs(c.stage, c.answers))
		if got.Group != c.want || got.Group != care.FitSuitable && len(got.Reasons) == 0 {
			t.Errorf("%s: got %v, want %s", c.name, got, c.want)
		}
	}
}

func TestEveryReasonOfTheGroupComesWithItsData(t *testing.T) {
	answers := but("can_sit", "no", "keeps_balance", "no", "unstable_heart_disease", "")
	got := ruleOf("32").fit(examinedAs("spastic", answers))

	wantReasons := []string{"Chưa tự ngồi được", "Chưa giữ được thăng bằng"}
	if got.Group != care.FitNotYet || !slices.Equal(got.Reasons, wantReasons) {
		t.Fatalf("got %s %v", got.Group, got.Reasons)
	}
	wantCauses := []care.FitCause{
		{Kind: care.CauseNotYet, Reason: "Chưa tự ngồi được", FactorCode: "can_sit", Value: "no"},
		{Kind: care.CauseNotYet, Reason: "Chưa giữ được thăng bằng", FactorCode: "keeps_balance", Value: "no"},
		{Kind: care.CauseMissing, Reason: "Chưa rõ: Bệnh tim chưa ổn định.", FactorCode: "unstable_heart_disease", Value: care.UnknownValue},
	}
	if !slices.Equal(got.Causes, wantCauses) {
		t.Errorf("got %+v", got.Causes)
	}
}

func TestACaneIsRuledOutOnlyWhenNeitherArmTakesWeight(t *testing.T) {
	const left, right = "arm_bears_weight:left_arm", "arm_bears_weight:right_arm"
	for name, c := range map[string]struct {
		together, leftArm, rightArm string
		want                        care.FitGroup
	}{
		"both arms weak":                     {"", "no", "no", care.FitLocked},
		"one arm strong":                     {"", "no", "yes", care.FitSuitable},
		"one arm strong, the other unknown":  {"", "yes", "", care.FitSuitable},
		"one arm weak, the other unknown":    {"", "no", "", care.FitMissingData},
		"nothing answered":                   {"", "", "", care.FitMissingData},
		"the older no still counts":          {"no", "yes", "yes", care.FitLocked},
		"the older yes":                      {"yes", "", "", care.FitSuitable},
		"both arms weak beside an older yes": {"yes", "no", "no", care.FitLocked},
	} {
		answers := but("arms_bear_weight", c.together, left, c.leftArm, right, c.rightArm)
		if got := ruleOf("42").fit(examinedAs("spastic", answers)); got.Group != c.want {
			t.Errorf("%s: got %v, want %s", name, got, c.want)
		}
	}

	got := ruleOf("42").fit(examinedAs("spastic", but("arms_bear_weight", "")))
	want := []string{"Chưa rõ: Tay chịu được lực (tay trái).", "Chưa rõ: Tay chịu được lực (tay phải)."}
	if !slices.Equal(got.Reasons, want) {
		t.Errorf("got %v", got.Reasons)
	}
}

func TestAnExerciseWithoutARuleLeavesTheCheckToTheDoctor(t *testing.T) {
	got := fitWithoutRule()
	if got.Group != care.FitCaution || !got.NeedsSelfCheck || len(got.Reasons) != 1 {
		t.Errorf("got %+v", got)
	}
	if on := got.In("left_arm"); on.Group != care.FitCaution || !on.NeedsSelfCheck {
		t.Errorf("an exercise done on no limb changed on one: %+v", on)
	}
}
