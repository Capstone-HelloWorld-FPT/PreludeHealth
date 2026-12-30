package treatment

import (
	"context"
	"strings"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

func isFresh(onset time.Time, isHourUnknown bool, now time.Time) bool {
	if isHourUnknown {
		yesterday := care.DateOf(now).AddDate(0, 0, -1)
		return !care.DateOf(onset).Before(yesterday)
	}
	return now.Before(onset.Add(24 * time.Hour))
}

func timeStage(onset time.Time, isHourUnknown bool, now time.Time) stageassessment.TimeStage {
	from, today := care.DateOf(onset), care.DateOf(now)
	switch {
	case isFresh(onset, isHourUnknown, now):
		return stageassessment.TimeStageHyperacute
	case today.Before(care.AddMonths(from, 3)):
		return stageassessment.TimeStageEarlyRecovery
	case today.Before(care.AddMonths(from, 6)):
		return stageassessment.TimeStageLateRecovery
	default:
		return stageassessment.TimeStageChronic
	}
}

type timeStaging struct {
	stage          stageassessment.TimeStage
	overrideReason string
	proposed       *stageassessment.ProposedTimeStage
	proposedReason string
}

func stagingOf(
	in *ExamineInput, actor care.Actor, latest *ent.ClinicalRecord, previous *ent.StageAssessment, now time.Time,
) timeStaging {
	body := &in.Body
	reason := strings.TrimSpace(body.TimeStageReason)
	counted := timeStaging{stage: timeStage(in.onset(), body.OnsetHourUnknown, now)}
	if !actor.Is(care.CoveringDoctor) {
		if body.TimeStageOverride == nil {
			return counted
		}
		return timeStaging{stage: stageassessment.TimeStage(*body.TimeStageOverride), overrideReason: reason}
	}

	staging := counted
	hasSameOnset := latest != nil && latest.OnsetAt != nil && latest.OnsetAt.Equal(in.onset()) &&
		latest.OnsetHourUnknown == body.OnsetHourUnknown
	if hasSameOnset && isOverridden(previous) {
		staging = timeStaging{stage: *previous.TimeStage, overrideReason: *previous.OverrideReason}
	}
	if body.TimeStageOverride != nil {
		proposed := stageassessment.ProposedTimeStage(*body.TimeStageOverride)
		staging.proposed, staging.proposedReason = &proposed, reason
	}
	return staging
}

func isOverridden(assessment *ent.StageAssessment) bool {
	return assessment != nil && assessment.TimeStageSource != nil &&
		*assessment.TimeStageSource == stageassessment.TimeStageSourceOverride
}

func hasOpenTimeProposal(assessment *ent.StageAssessment) bool {
	return assessment.TimeStageStatus != nil && *assessment.TimeStageStatus == stageassessment.TimeStageStatusProposed
}

func (f *Feature) decideTimeStage(ctx context.Context, acc *ent.Account, in *StageDecisionInput) (*rest.Body[examinationBody], error) {
	return f.decideProposedStage(ctx, acc, in, func(db *ent.Client, it proposedStage) (int64, error) {
		assessment := it.assessment
		wanted := stageassessment.TimeStageStatusRejected
		if it.isConfirmed {
			wanted = stageassessment.TimeStageStatusConfirmed
		}
		if assessment.TimeStageStatus == nil {
			return 0, errNoProposedStage()
		}
		if *assessment.TimeStageStatus == wanted {
			return 0, nil
		}
		if !hasOpenTimeProposal(assessment) {
			return 0, errStageDecided()
		}

		proposed := stageassessment.TimeStage(*assessment.ProposedTimeStage)
		proposer := *assessment.TimeStageProposedBy
		update := assessment.Update().SetTimeStageStatus(wanted).SetTimeStageDecidedBy(acc.ID).
			SetNillableTimeStageDecisionNote(textOrNil(it.reason))
		if it.isConfirmed {
			update.SetTimeStage(proposed).SetTimeStageSource(stageassessment.TimeStageSourceOverride).
				SetNillableOverrideReason(assessment.ProposedTimeStageReason)
		}
		if err := update.Exec(ctx); err != nil {
			return 0, err
		}
		if err := f.Log(ctx, db, it.actor, it.cs, "time_stage."+string(wanted), "clinical_record", in.ID.ID); err != nil {
			return 0, err
		}
		isChanged := it.isConfirmed && *assessment.TimeStage != proposed
		if !isChanged {
			return proposer, nil
		}
		return proposer, f.afterNewStage(ctx, db, it.actor, it.cs, in.ID.ID, changedStages(true, false))
	})
}
