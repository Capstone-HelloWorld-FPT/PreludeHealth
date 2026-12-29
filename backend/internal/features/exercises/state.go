package exercises

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalfinding"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
)

type state struct {
	examination   *ent.ClinicalRecord
	isHyperacute  bool
	clinicalStage stageassessment.ClinicalStage
	findings      map[string][]*ent.ClinicalFinding
}

func byFactor(findings []*ent.ClinicalFinding) map[string][]*ent.ClinicalFinding {
	grouped := map[string][]*ent.ClinicalFinding{}
	for _, finding := range findings {
		grouped[finding.FactorCode] = append(grouped[finding.FactorCode], finding)
	}
	return grouped
}

func readState(ctx context.Context, db *ent.Client, examination *ent.ClinicalRecord) (state, error) {
	findings, err := db.ClinicalFinding.Query().Where(clinicalfinding.ClinicalRecordIDEQ(examination.ID)).All(ctx)
	if err != nil {
		return state{}, err
	}
	isHyperacute, err := db.StageAssessment.Query().Where(
		stageassessment.ClinicalRecordIDEQ(examination.ID),
		stageassessment.TimeStageEQ(stageassessment.TimeStageHyperacute),
	).Exist(ctx)
	if err != nil {
		return state{}, err
	}
	clinicalStage, err := care.ConfirmedStage(ctx, db, examination.EpisodeID)
	if err != nil {
		return state{}, err
	}
	return state{
		examination: examination, isHyperacute: isHyperacute, clinicalStage: clinicalStage, findings: byFactor(findings),
	}, nil
}
