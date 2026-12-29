package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalfinding"
)

type FindingInput struct {
	FactorCode string  `json:"factor_code" enum:"can_sit,keeps_balance,can_stand,follows_commands,arms_bear_weight,orthostatic_hypotension,unstable_heart_disease,unhealed_fracture"`
	Answer     string  `json:"answer" enum:"yes,no"`
	BodyRegion *string `json:"body_region,omitempty" enum:"arm,leg,trunk" doc:"Where the fracture is"`
}

func findingsOf(ctx context.Context, db *ent.Client, recordID uuid.UUID) ([]*ent.ClinicalFinding, error) {
	return db.ClinicalFinding.Query().Where(clinicalfinding.ClinicalRecordIDEQ(recordID)).
		Order(ent.Asc(clinicalfinding.FieldFactorCode, clinicalfinding.FieldID)).All(ctx)
}
