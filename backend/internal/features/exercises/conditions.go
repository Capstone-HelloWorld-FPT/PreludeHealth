package exercises

import (
	"slices"
	"strings"

	"preludehealth/backend/internal/platform/care"
)

type truth int

const (
	no truth = iota
	unknown
	yes
)

type evidence struct {
	factor, region, value string
	grade                 *int
}

// condition is something the guideline names, and how an examination answers it.
type condition struct {
	reason string
	check  func(examined state) (truth, []evidence)
}

var questions = map[string]string{
	"arm_bears_weight":        "Tay chịu được lực",
	"can_sit":                 "Tự ngồi được",
	"clinical_stage":          "Giai đoạn lâm sàng đã xác nhận",
	"follows_commands":        "Làm theo được hướng dẫn",
	"keeps_balance":           "Giữ được thăng bằng",
	"orthostatic_hypotension": "Hạ huyết áp khi đứng",
	"unhealed_fracture":       "Gãy xương chưa liền",
	"unstable_heart_disease":  "Bệnh tim chưa ổn định",
}

var limbNames = map[string]string{
	"left_arm": "tay trái", "right_arm": "tay phải", "left_leg": "chân trái", "right_leg": "chân phải",
}

var opposites = map[string]string{"yes": "no", "no": "yes"}

func unanswered(factor, region string) evidence {
	return evidence{factor: factor, region: region, value: care.UnknownValue}
}

func answered(factor, trigger, reason string) condition {
	return condition{reason, func(examined state) (truth, []evidence) {
		var found []evidence
		isRuledOut := false
		for _, finding := range examined.findings[factor] {
			switch finding.Value {
			case trigger:
				found = append(found, evidence{factor: factor, region: care.Or0(finding.BodyRegion), value: finding.Value})
			case opposites[trigger]:
				isRuledOut = true
			}
		}
		switch {
		case len(found) > 0:
			return yes, found
		case isRuledOut:
			return no, nil
		default:
			return unknown, []evidence{unanswered(factor, "")}
		}
	}}
}

func armsBearNoWeight(reason string) condition {
	const bothArms, eachArm = "arms_bear_weight", "arm_bears_weight"
	return condition{reason, func(examined state) (truth, []evidence) {
		together := examined.answer(bothArms, "")
		if together == "no" {
			return yes, []evidence{{factor: bothArms, value: together}}
		}

		var weak, unknownArms []evidence
		isOneArmStrong := false
		for _, arm := range []string{"left_arm", "right_arm"} {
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
		case len(weak) == 2:
			return yes, weak
		case isOneArmStrong || together == "yes":
			return no, nil
		default:
			return unknown, unknownArms
		}
	}}
}

func inFlaccidStage(reason string) condition {
	const factor = "clinical_stage"
	return condition{reason, func(examined state) (truth, []evidence) {
		switch examined.clinicalStage {
		case "":
			return unknown, []evidence{unanswered(factor, "")}
		case "flaccid":
			return yes, []evidence{{factor: factor, value: string(examined.clinicalStage)}}
		default:
			return no, nil
		}
	}}
}

func (c condition) causes(examined state, whenHolds, whenUnknown care.CauseKind) []care.FitCause {
	holds, found := c.check(examined)
	if holds == no {
		return nil
	}
	causes := make([]care.FitCause, len(found))
	for i, it := range found {
		kind, reason := whenHolds, c.reason
		if holds == unknown {
			kind, reason = whenUnknown, missingAnswer(it)
		}
		causes[i] = care.FitCause{
			Kind: kind, Reason: reason, FactorCode: it.factor, BodyRegion: it.region, Value: it.value, Grade: it.grade,
		}
	}
	return causes
}

func missingAnswer(it evidence) string {
	var reason strings.Builder
	reason.WriteString("Chưa rõ: " + questions[it.factor])
	if name, isLimb := limbNames[it.region]; isLimb {
		reason.WriteString(" (" + name + ")")
	}
	reason.WriteString(".")
	return reason.String()
}

func reasonsOf(conditions []condition) []string {
	reasons := []string{}
	for _, c := range conditions {
		if !slices.Contains(reasons, c.reason) {
			reasons = append(reasons, c.reason)
		}
	}
	return reasons
}
