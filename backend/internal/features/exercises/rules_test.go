package exercises

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
)

var examinedAt = time.Date(2026, time.March, 20, 2, 0, 0, 0, time.UTC)

func onsetDaysAgo(days int) *ent.ClinicalRecord {
	onset := examinedAt.AddDate(0, 0, -days)
	return &ent.ClinicalRecord{RecordedAt: examinedAt, OnsetAt: &onset, IsStroke: true}
}

func examinedAs(stage string, answers map[string]string) state {
	var findings []*ent.ClinicalFinding
	for key, answer := range answers {
		if answer == "" {
			continue
		}
		factor, region, hasRegion := strings.Cut(key, ":")
		value, class, hasClass := strings.Cut(answer, "/")
		finding := &ent.ClinicalFinding{FactorCode: factor, Value: value}
		if hasRegion && region != "" {
			finding.BodyRegion = &region
		}
		if grade, err := strconv.Atoi(value); err == nil {
			finding.Value, finding.Grade = "graded", &grade
		}
		if grade, err := strconv.Atoi(class); hasClass && err == nil {
			finding.Grade = &grade
		}
		findings = append(findings, finding)
	}
	examined := state{examination: onsetDaysAgo(30), findings: byFactor(findings)}
	switch stage {
	case "flaccid":
		examined.clinicalStage = "flaccid"
	case "spastic":
		examined.clinicalStage = "spastic"
	}
	return examined
}

var well = func() map[string]string {
	answers := map[string]string{}
	for _, factor := range []string{
		"can_sit", "keeps_sitting_balance", "keeps_balance", "can_stand", "follows_commands", "cooperates",
		"arms_bear_weight", "extends_wrist_and_fingers", "controls_movement", "holds_posture",
	} {
		answers[factor] = "yes"
	}
	for _, factor := range []string{
		"cognitive_impairment", "headache_or_dizziness", "acute_illness_phase", "orthostatic_hypotension",
		"acute_myocardial_infarction", "unstable_angina", "heart_failure", "hypertensive_crisis", "unstable_heart_disease",
		"shock", "bleeding_risk", "acute_respiratory_failure", "severe_internal_disease", "spinal_deformity",
		"spinal_instability", "disc_herniation", "severe_osteoporosis", "pseudohypertrophic_atrophy",
		"nasopharyngeal_cancer", "electrode_allergy",
		"unhealed_fracture", "recent_injury", "unhealed_injury", "joint_dislocation", "joint_inflammation", "open_wound",
		"pressure_ulcer", "recent_surgery", "movement_may_harm", "bony_joint_block", "acute_movement_pain", "hematoma",
		"edema", "protective_contracture",
	} {
		answers[factor] = "no"
	}
	for _, limb := range allLimbs {
		answers["muscle_strength:"+limb] = "5"
		answers["reduced_sensation:"+limb] = "no"
		answers["spasticity:"+limb] = "no"
	}
	for _, leg := range legs {
		answers["spasticity:"+leg] = "yes"
	}
	for _, arm := range arms {
		answers["arm_bears_weight:"+arm] = "yes"
	}
	return answers
}()

func but(changes ...string) map[string]string {
	answers := maps.Clone(well)
	for i := 0; i < len(changes); i += 2 {
		answers[changes[i]] = changes[i+1]
	}
	return answers
}

func fitOf(t *testing.T, code string, examined state) care.ExerciseFit {
	t.Helper()
	r, hasRule := ruleOf(code)
	if !hasRule {
		t.Fatalf("no rule for %s", code)
	}
	return r.fit(examined)
}

func TestTheStrictestGroupWinsAndNothingIsGuessed(t *testing.T) {
	for _, r := range catalogue {
		if got := r.fit(examinedAs("spastic", well)); got.Group != care.FitSuitable {
			t.Errorf("%s doesn't suit somebody well: %v", r.code, got.Reasons)
		}
		nothing := state{examination: &ent.ClinicalRecord{RecordedAt: examinedAt}}
		got := r.fit(nothing)
		canBeRuledOut := len(r.locks)+len(r.notYet) > 0
		if canBeRuledOut && got.Group != care.FitMissingData || !canBeRuledOut && got.Group != care.FitCaution {
			t.Errorf("%s without answers is %s", r.code, got.Group)
		}
	}
	for _, c := range []struct {
		name, code, stage string
		answers           map[string]string
		want              care.FitGroup
	}{
		{"low pressure rules out standing up", "36", "spastic", but("orthostatic_hypotension", "yes"), care.FitLocked},
		{"a lock wins over not yet", "42", "spastic", but("arms_bear_weight", "no", "orthostatic_hypotension", "yes"), care.FitLocked},
		{"a lock wins over a missing answer", "36", "spastic", map[string]string{"orthostatic_hypotension": "yes"}, care.FitLocked},
		{"not yet wins over a missing answer", "32", "spastic", map[string]string{"orthostatic_hypotension": "yes"}, care.FitNotYet},
		{"an unanswered lock is missing data, also beside a caution", "36", "spastic", but("orthostatic_hypotension", "", "keeps_balance", "no"), care.FitMissingData},
		{"an unanswered caution is a caution", "36", "spastic", but("follows_commands", ""), care.FitCaution},
		{"walking in the flaccid stage", "32", "flaccid", well, care.FitCaution},
		{"walking without a confirmed stage", "32", "", well, care.FitCaution},
	} {
		got := fitOf(t, c.code, examinedAs(c.stage, c.answers))
		if got.Group != c.want || len(got.Reasons) == 0 {
			t.Errorf("%s: got %s %v, want %s", c.name, got.Group, got.Reasons, c.want)
		}
	}
}

func TestEveryReasonOfTheGroupComesWithItsData(t *testing.T) {
	answers := but("can_sit", "no", "keeps_sitting_balance", "no", "unstable_heart_disease", "")
	got := fitOf(t, "32", examinedAs("spastic", answers))

	wantReasons := []string{"Chưa tự ngồi được", "Chưa giữ được thăng bằng khi ngồi"}
	if got.Group != care.FitNotYet || !slices.Equal(got.Reasons, wantReasons) {
		t.Fatalf("got %s %v", got.Group, got.Reasons)
	}
	wantCauses := []care.FitCause{
		{Kind: care.CauseNotYet, Reason: "Chưa tự ngồi được", FactorCode: "can_sit", Value: "no"},
		{Kind: care.CauseNotYet, Reason: "Chưa giữ được thăng bằng khi ngồi", FactorCode: "keeps_sitting_balance", Value: "no"},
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
		if got := fitOf(t, "42", examinedAs("spastic", answers)); got.Group != c.want {
			t.Errorf("%s: got %s %v, want %s", name, got.Group, got.Reasons, c.want)
		}
	}

	got := fitOf(t, "42", examinedAs("spastic", but("arms_bear_weight", "", left, "", right, "")))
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
