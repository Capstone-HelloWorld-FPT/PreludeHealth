package treatment

import (
	"time"

	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
)

func isFresh(onset, now time.Time) bool { return now.Before(onset.Add(24 * time.Hour)) }

// timeStage counts how long ago the stroke began.
func timeStage(onset, now time.Time) stageassessment.TimeStage {
	from, today := care.DateOf(onset), care.DateOf(now)
	switch {
	case isFresh(onset, now):
		return stageassessment.TimeStageHyperacute
	case !today.After(care.AddMonths(from, 3)):
		return stageassessment.TimeStageEarlyRecovery
	case !today.After(care.AddMonths(from, 6)):
		return stageassessment.TimeStageLateRecovery
	default:
		return stageassessment.TimeStageChronic
	}
}
