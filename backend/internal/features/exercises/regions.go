package exercises

import (
	"slices"

	"preludehealth/backend/internal/platform/care"
)

var arms = []string{"left_arm", "right_arm"}

func within(factor, reason string, regions ...string) condition {
	return condition{reason, func(examined state, _ string) (truth, []evidence) {
		return examined.problemIn(factor, regions...)
	}}
}

func onLimb(factor, reason string) condition {
	return condition{reason, func(examined state, limb string) (truth, []evidence) {
		return examined.problemIn(factor, limb)
	}}
}

func (s state) problemIn(factor string, regions ...string) (truth, []evidence) {
	var found []evidence
	isAnswered := false
	for _, finding := range s.findings[factor] {
		isAnswered = isAnswered || finding.Value == "yes" || finding.Value == "no"
		recorded := care.Or0(finding.BodyRegion)
		isHere := slices.ContainsFunc(regions, func(region string) bool { return mayBe(recorded, region) })
		if finding.Value == "yes" && isHere {
			found = append(found, evidence{factor: factor, region: recorded, value: finding.Value})
		}
	}
	switch {
	case len(found) > 0:
		return yes, found
	case isAnswered:
		return no, nil
	default:
		return unknown, []evidence{unanswered(factor, "")}
	}
}

func mayBe(recorded, region string) bool {
	switch recorded {
	case region, "":
		return true
	case "arm":
		return region == "left_arm" || region == "right_arm"
	case "leg":
		return region == "left_leg" || region == "right_leg"
	case "trunk":
		return region == "spine" || region == "pelvis"
	default:
		return false
	}
}

func limbAnswered(factor, trigger, reason string) condition {
	return condition{reason, func(examined state, limb string) (truth, []evidence) {
		switch value := examined.answer(factor, limb); value {
		case trigger:
			return yes, []evidence{{factor: factor, region: limb, value: value}}
		case opposites[trigger]:
			return no, nil
		default:
			return unknown, []evidence{unanswered(factor, limb)}
		}
	}}
}

func weakLimb(reason string) condition {
	const factor = "muscle_strength"
	return condition{reason, func(examined state, limb string) (truth, []evidence) {
		grade := examined.grade(factor, limb)
		switch {
		case grade == nil:
			return unknown, []evidence{unanswered(factor, limb)}
		case *grade < 3:
			return yes, []evidence{{factor: factor, region: limb, value: "graded", grade: grade}}
		default:
			return no, nil
		}
	}}
}

func armsParalysed(reason string) condition {
	const factor = "muscle_strength"
	return condition{reason, func(examined state, _ string) (truth, []evidence) {
		var paralysed, unknownArms []evidence
		for _, arm := range arms {
			grade := examined.grade(factor, arm)
			switch {
			case grade == nil:
				unknownArms = append(unknownArms, unanswered(factor, arm))
			case *grade == 0:
				paralysed = append(paralysed, evidence{factor: factor, region: arm, value: "graded", grade: grade})
			default:
				return no, nil
			}
		}
		if len(paralysed) == len(arms) {
			return yes, paralysed
		}
		return unknown, unknownArms
	}}
}

func armsBearNoWeight(reason string) condition {
	const bothArms, eachArm = "arms_bear_weight", "arm_bears_weight"
	return condition{reason, func(examined state, _ string) (truth, []evidence) {
		together := examined.answer(bothArms, "")
		if together == "no" {
			return yes, []evidence{{factor: bothArms, value: together}}
		}

		var weak, unknownArms []evidence
		isOneArmStrong := false
		for _, arm := range arms {
			switch examined.answer(eachArm, arm) {
			case "no":
				weak = append(weak, evidence{factor: eachArm, region: arm, value: "no"})
			case "yes":
				isOneArmStrong = true
			default:
				unknownArms = append(unknownArms, unanswered(eachArm, arm))
			}
		}
		switch {
		case len(weak) == len(arms):
			return yes, weak
		case isOneArmStrong || together == "yes":
			return no, nil
		default:
			return unknown, unknownArms
		}
	}}
}
