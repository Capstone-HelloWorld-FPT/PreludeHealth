package treatment

import (
	"testing"
	"time"

	"preludehealth/backend/ent/stageassessment"
)

func at(t *testing.T, text string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, text+"+07:00")
	if err != nil {
		t.Fatal(err)
	}
	return parsed.UTC()
}

func TestTheLaterStageBeginsOnTheBoundary(t *testing.T) {
	const fresh, early, late, chronic = stageassessment.TimeStageHyperacute, stageassessment.TimeStageEarlyRecovery,
		stageassessment.TimeStageLateRecovery, stageassessment.TimeStageChronic
	for _, c := range []struct {
		onset, now    string
		isHourUnknown bool
		want          stageassessment.TimeStage
	}{
		{"2026-03-10T08:00:00", "2026-03-11T07:59:59.999999", false, fresh},
		{"2026-03-10T08:00:00", "2026-03-11T08:00:00", false, early},
		{"2026-01-15T01:00:00", "2026-04-14T23:59:00", false, early},
		{"2026-01-15T01:00:00", "2026-04-15T00:00:00", false, late},
		{"2026-01-15T01:00:00", "2026-07-14T23:59:00", false, late},
		{"2026-01-15T01:00:00", "2026-07-15T00:00:00", false, chronic},
		{"2026-11-30T12:00:00", "2027-02-27T12:00:00", false, early},
		{"2026-11-30T12:00:00", "2027-02-28T12:00:00", false, late},
		{"2026-11-30T12:00:00", "2027-05-30T12:00:00", false, chronic},
		{"2026-08-31T12:00:00", "2026-11-30T12:00:00", false, late},
		{"2026-08-31T12:00:00", "2027-02-28T12:00:00", false, chronic},
		{"2027-11-30T12:00:00", "2028-02-28T12:00:00", false, early},
		{"2027-11-30T12:00:00", "2028-02-29T12:00:00", false, late},
		{"2026-03-10T00:00:00", "2026-03-10T09:00:00", true, fresh},
		{"2026-03-10T00:00:00", "2026-03-11T23:59:00", true, fresh},
		{"2026-03-10T00:00:00", "2026-03-12T00:00:00", true, early},
	} {
		if got := timeStage(at(t, c.onset), c.isHourUnknown, at(t, c.now)); got != c.want {
			t.Errorf("from %s to %s (hour unknown: %t): got %s, want %s", c.onset, c.now, c.isHourUnknown, got, c.want)
		}
	}
}
