package exercises

import (
	"slices"
	"strings"
	"testing"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
)

func TestTheAffectedArmIsNotForcedInTheFirstTwoWeeks(t *testing.T) {
	lateEvening := onsetDaysAgo(14)
	lateEvening.RecordedAt = time.Date(2026, time.March, 19, 17, 30, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		examination *ent.ClinicalRecord
		want        care.FitGroup
	}{
		"13 days":                    {onsetDaysAgo(13), care.FitLocked},
		"the 14th day":               {onsetDaysAgo(14), care.FitSuitable},
		"the 14th day by the clinic": {lateEvening, care.FitSuitable},
		"less than a day ago":        {onsetDaysAgo(0), care.FitLocked},
		"no onset":                   {&ent.ClinicalRecord{RecordedAt: examinedAt}, care.FitMissingData},
	} {
		examined := examinedAs("spastic", well)
		examined.examination = c.examination
		if got := fitOf(t, "161", examined); got.Group != c.want {
			t.Errorf("%s: got %s %v, want %s", name, got.Group, got.Reasons, c.want)
		}
	}
}

func TestAnEmergencyStaysOneUnderAnotherTimeStage(t *testing.T) {
	suspected := onsetDaysAgo(30)
	suspected.IsNewStrokeSuspected = true
	yesterday := onsetDaysAgo(1)
	yesterday.OnsetHourUnknown = true
	for name, c := range map[string]struct {
		examination  *ent.ClinicalRecord
		isHyperacute bool
		want         string
	}{
		"a new stroke suspected":     {suspected, false, "Còn tình trạng cấp cứu"},
		"stored as hyperacute":       {onsetDaysAgo(30), true, "Còn tình trạng cấp cứu"},
		"a fresh onset":              {onsetDaysAgo(0), false, "Còn tình trạng cấp cứu"},
		"yesterday, hour unknown":    {yesterday, false, "Còn tình trạng cấp cứu"},
		"no onset, nothing to count": {&ent.ClinicalRecord{RecordedAt: examinedAt}, false, "Chưa rõ: Ngày giờ khởi phát."},
	} {
		examined := examinedAs("spastic", well)
		examined.examination, examined.isHyperacute = c.examination, c.isHyperacute
		got := fitOf(t, "162", examined)
		if got.Group != care.FitCaution || !slices.Equal(got.Reasons, []string{c.want}) {
			t.Errorf("%s: got %s %v", name, got.Group, got.Reasons)
		}
	}
}

func TestStandingAndWalkingWaitForSitting(t *testing.T) {
	for _, factor := range []string{"can_sit", "keeps_sitting_balance"} {
		if got := fitOf(t, "32", examinedAs("spastic", but(factor, "no"))); got.Group != care.FitNotYet {
			t.Errorf("%s: got %s", factor, got.Group)
		}
	}
	for _, factor := range []string{"unstable_heart_disease", "severe_internal_disease"} {
		if got := fitOf(t, "32", examinedAs("spastic", but(factor, "yes"))); got.Group != care.FitNotYet {
			t.Errorf("%s: got %s", factor, got.Group)
		}
	}
}

func TestADropInBloodPressureStopsWhatIsDoneStanding(t *testing.T) {
	low := examinedAs("spastic", but("orthostatic_hypotension", "yes"))
	for code, want := range map[string]care.FitGroup{
		"36": care.FitLocked, "37": care.FitLocked, "32": care.FitNotYet, "38": care.FitNotYet, "39": care.FitNotYet,
		"42": care.FitNotYet, "44": care.FitNotYet, "45": care.FitNotYet, "35": care.FitSuitable,
	} {
		if got := fitOf(t, code, low); got.Group != want {
			t.Errorf("%s: got %s, want %s", code, got.Group, want)
		}
	}
}

func TestAProblemOfOneLimbLeavesTheOthers(t *testing.T) {
	resistance := fitOf(t, "53", examinedAs("spastic", but("muscle_strength:right_arm", "2", "muscle_strength:right_leg", "4")))
	if resistance.Group != care.FitLocked || len(resistance.Regions) != 4 {
		t.Errorf("on the whole: %s", resistance.Group)
	}
	for limb, want := range map[string]care.FitGroup{
		"right_arm": care.FitLocked, "right_leg": care.FitSuitable, "left_arm": care.FitSuitable, "": care.FitLocked,
		"spine": care.FitLocked,
	} {
		if got := resistance.In(limb); got.Group != want {
			t.Errorf("%q: got %s %v, want %s", limb, got.Group, got.Reasons, want)
		}
	}
	want := []string{"Cơ lực dưới bậc 3 (tay phải)"}
	if !slices.Equal(resistance.Reasons, want) {
		t.Errorf("got %v", resistance.Reasons)
	}

	ofEverybody := fitOf(t, "53", examinedAs("spastic", but("pseudohypertrophic_atrophy", "yes")))
	for _, limb := range allLimbs {
		if got := ofEverybody.In(limb); got.Group != care.FitLocked {
			t.Errorf("%s: an illness of the whole patient gave %s", limb, got.Group)
		}
	}

	for name, c := range map[string]struct {
		code, limb string
		answers    map[string]string
		want       care.FitGroup
	}{
		"no spasticity in that leg":   {"77", "right_leg", but("spasticity:right_leg", "no"), care.FitLocked},
		"the other leg is stiff":      {"77", "left_leg", but("spasticity:right_leg", "no"), care.FitSuitable},
		"a leg nobody tested":         {"77", "left_leg", but("spasticity:left_leg", ""), care.FitMissingData},
		"a numb arm":                  {"202", "left_arm", but("reduced_sensation:left_arm", "yes"), care.FitLocked},
		"an arm nobody tested":        {"202", "left_arm", but("reduced_sensation:left_arm", ""), care.FitMissingData},
		"a new injury":                {"49", "left_arm", but("recent_injury:left_arm", "yes", "recent_injury", ""), care.FitLocked},
		"an older injury, passive":    {"49", "left_arm", but("unhealed_injury:left_arm", "yes", "unhealed_injury", ""), care.FitSuitable},
		"an older injury may sprain":  {"50", "left_arm", but("unhealed_injury:left_arm", "yes", "unhealed_injury", ""), care.FitLocked},
		"an older injury, resistance": {"53", "left_arm", but("unhealed_injury:left_arm", "yes", "unhealed_injury", ""), care.FitCaution},
		"a new injury, resistance":    {"53", "left_arm", but("recent_injury:left_arm", "yes", "recent_injury", ""), care.FitCaution},
		"the heart, resistance":       {"53", "left_arm", but("unstable_heart_disease", "yes"), care.FitCaution},
		"too weak to move alone":      {"51", "left_arm", but("muscle_strength:left_arm", "2"), care.FitNotYet},
		"weak, stretching":            {"54", "left_arm", but("muscle_strength:left_arm", "2"), care.FitCaution},
	} {
		if got := fitOf(t, c.code, examinedAs("spastic", c.answers)).In(c.limb); got.Group != c.want {
			t.Errorf("%s: got %s %v, want %s", name, got.Group, got.Reasons, c.want)
		}
	}
}

func TestParallelBarsNeedOneArmThatMoves(t *testing.T) {
	const left, right = "muscle_strength:left_arm", "muscle_strength:right_arm"
	for name, c := range map[string]struct {
		leftArm, rightArm string
		want              care.FitGroup
	}{
		"both paralysed":                   {"0", "0", care.FitLocked},
		"one moves":                        {"0", "1", care.FitSuitable},
		"one moves, the other unknown":     {"1", "", care.FitSuitable},
		"one paralysed, the other unknown": {"0", "", care.FitMissingData},
	} {
		if got := fitOf(t, "39", examinedAs("spastic", but(left, c.leftArm, right, c.rightArm))); got.Group != c.want {
			t.Errorf("%s: got %s, want %s", name, got.Group, c.want)
		}
	}
}

func TestOnlyABadHeartFailureAsksForCautionOnTheBike(t *testing.T) {
	for answer, want := range map[string]care.FitGroup{
		"no": care.FitSuitable, "yes/2": care.FitSuitable, "yes/3": care.FitCaution, "yes/4": care.FitCaution,
		"yes": care.FitCaution, "": care.FitCaution,
	} {
		if got := fitOf(t, "67", examinedAs("spastic", but("heart_failure", answer))); got.Group != want {
			t.Errorf("%q: got %s, want %s", answer, got.Group, want)
		}
	}
}

func TestAFractureCountsWhereItIs(t *testing.T) {
	broken := func(region string) state {
		return examinedAs("spastic", but("unhealed_fracture", "", "unhealed_fracture:"+region, "yes"))
	}
	for region, isSittingRuledOut := range map[string]bool{
		"spine": true, "pelvis": true, "trunk": true, "": true, "left_arm": false, "arm": false, "leg": false, "chest": false,
	} {
		if got := fitOf(t, "34", broken(region)); (got.Group == care.FitLocked) != isSittingRuledOut {
			t.Errorf("sitting up with a fracture of %q: %s", region, got.Group)
		}
	}
	for region, ruledOut := range map[string][]string{
		"arm": {"left_arm", "right_arm"}, "leg": {"left_leg", "right_leg"}, "": allLimbs, "trunk": nil, "left_leg": {"left_leg"},
	} {
		passive := fitOf(t, "49", broken(region))
		for _, limb := range allLimbs {
			if got := passive.In(limb); (got.Group == care.FitLocked) != slices.Contains(ruledOut, limb) {
				t.Errorf("moving %s with a fracture of %q: %s", limb, region, got.Group)
			}
		}
	}
}

func TestABlankColumnIsSaidAndNeverCalledSafe(t *testing.T) {
	for _, code := range []string{"32", "91", "94", "162"} {
		got := fitOf(t, code, examinedAs("spastic", well))
		if got.Group != care.FitSuitable || !slices.Contains(got.NotStated, "locks") {
			t.Errorf("%s: got %s %v", code, got.Group, got.NotStated)
		}
	}
	for _, r := range catalogue {
		texts := slices.Concat(reasonsOf(r.locks), reasonsOf(r.notYet), reasonsOf(r.cautions), r.fit(examinedAs("", nil)).Reasons)
		for _, text := range texts {
			if strings.Contains(strings.ToLower(text), "an toàn") {
				t.Errorf("%s calls it safe: %s", r.code, text)
			}
		}
	}
}

func TestTheCatalogueIsTheWholeTable(t *testing.T) {
	want := []string{
		"33", "34", "35", "36", "37", "32", "38", "39", "42", "44", "45", "49", "50", "51", "53", "54", "67", "77", "84",
		"88", "89", "90", "91", "94", "98", "161", "162", "202",
	}
	var codes, names []string
	for _, r := range catalogue {
		for _, before := range r.after {
			if !slices.Contains(codes, before) {
				t.Errorf("%s comes after %s, which isn't listed before it", r.code, before)
			}
		}
		if slices.Contains(names, r.name) || r.page == 0 || r.version < 1 {
			t.Errorf("%s: %q, page %d, version %d", r.code, r.name, r.page, r.version)
		}
		codes, names = append(codes, r.code), append(names, r.name)

		if len(r.limbs) == 0 {
			continue
		}
		for limb, at := range r.fit(examinedAs("spastic", nil)).Regions {
			if !slices.Contains(allLimbs, limb) || at.Group == care.FitSuitable {
				t.Errorf("%s on %s without answers is %s", r.code, limb, at.Group)
			}
		}
	}
	if !slices.Equal(codes, want) {
		t.Errorf("got %v", codes)
	}

	nothing := state{examination: &ent.ClinicalRecord{RecordedAt: examinedAt}}
	for _, r := range catalogue {
		for _, reason := range r.fit(nothing).Reasons {
			if strings.HasPrefix(reason, "Chưa rõ: .") || strings.HasPrefix(reason, "Chưa rõ: (") {
				t.Errorf("%s asks a question without a name", r.code)
			}
		}
	}
}
