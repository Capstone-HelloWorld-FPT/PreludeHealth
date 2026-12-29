package exercises

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalfinding"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
)

type state struct {
	findings      map[string][]*ent.ClinicalFinding
	clinicalStage stageassessment.ClinicalStage
}

func newState(findings []*ent.ClinicalFinding, clinicalStage stageassessment.ClinicalStage) state {
	byFactor := map[string][]*ent.ClinicalFinding{}
	for _, finding := range findings {
		byFactor[finding.FactorCode] = append(byFactor[finding.FactorCode], finding)
	}
	return state{findings: byFactor, clinicalStage: clinicalStage}
}

func (s state) answer(factor, region string) string {
	for _, finding := range s.findings[factor] {
		if care.Or0(finding.BodyRegion) == region {
			return finding.Value
		}
	}
	return ""
}

func readState(ctx context.Context, db *ent.Client, examination *ent.ClinicalRecord) (state, error) {
	findings, err := db.ClinicalFinding.Query().Where(clinicalfinding.ClinicalRecordIDEQ(examination.ID)).All(ctx)
	if err != nil {
		return state{}, err
	}
	clinicalStage, err := care.ConfirmedStage(ctx, db, examination.EpisodeID)
	if err != nil {
		return state{}, err
	}
	return newState(findings, clinicalStage), nil
}
