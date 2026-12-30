package exercises

import "preludehealth/backend/internal/platform/care"

var opposites = map[string]string{"yes": "no", "no": "yes"}

func answered(factor, trigger, reason string) condition {
	return condition{reason, func(examined state, _ string) (truth, []evidence) {
		switch value := examined.answer(factor, ""); value {
		case trigger:
			return yes, []evidence{{factor: factor, value: value}}
		case opposites[trigger]:
			return no, nil
		default:
			return unknown, []evidence{unanswered(factor, "")}
		}
	}}
}

func severeHeartFailure(reason string) condition {
	const factor = "heart_failure"
	return condition{reason, func(examined state, _ string) (truth, []evidence) {
		value, class := examined.answer(factor, ""), examined.grade(factor, "")
		switch {
		case value == "no":
			return no, nil
		case value != "yes" || class == nil:
			return unknown, []evidence{unanswered(factor, "")}
		case *class >= 3:
			return yes, []evidence{{factor: factor, value: value, grade: class}}
		default:
			return no, nil
		}
	}}
}

func (s state) answer(factor, region string) string {
	for _, finding := range s.findings[factor] {
		if care.Or0(finding.BodyRegion) == region {
			return finding.Value
		}
	}
	return ""
}

func (s state) grade(factor, region string) *int {
	for _, finding := range s.findings[factor] {
		if care.Or0(finding.BodyRegion) == region {
			return finding.Grade
		}
	}
	return nil
}
