package exercises

import (
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
)

func inFlaccidStage(reason string) condition {
	const factor = "clinical_stage"
	return condition{reason, func(examined state, _ string) (truth, []evidence) {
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

func inEmergency(reason string) condition {
	return condition{reason, func(examined state, _ string) (truth, []evidence) {
		record := examined.examination
		switch {
		case record.IsNewStrokeSuspected:
			return yes, []evidence{{factor: "is_new_stroke_suspected", value: "yes"}}
		case examined.isHyperacute || beganWithinADay(record):
			return yes, []evidence{{factor: "time_stage", value: "hyperacute"}}
		case record.OnsetAt == nil:
			return unknown, []evidence{unanswered("onset_at", "")}
		default:
			return no, nil
		}
	}}
}

func beganWithinADay(record *ent.ClinicalRecord) bool {
	if record.OnsetAt == nil {
		return false
	}
	if record.OnsetHourUnknown {
		dayBefore := care.DateOf(record.RecordedAt).AddDate(0, 0, -1)
		return !care.DateOf(*record.OnsetAt).Before(dayBefore)
	}
	return record.RecordedAt.Before(record.OnsetAt.Add(24 * time.Hour))
}

func inFirstTwoWeeks(reason string) condition {
	const factor = "onset_at"
	return condition{reason, func(examined state, _ string) (truth, []evidence) {
		record := examined.examination
		if record.OnsetAt == nil {
			return unknown, []evidence{unanswered(factor, "")}
		}
		onsetDay := care.DateOf(*record.OnsetAt)
		if care.DateOf(record.RecordedAt).Before(onsetDay.AddDate(0, 0, 14)) {
			return yes, []evidence{{factor: factor, value: onsetDay.Format(time.DateOnly)}}
		}
		return no, nil
	}}
}
