package patients

import (
	"context"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type TrainingAddressInput struct {
	rest.ID
	Body struct {
		Address string `json:"address" minLength:"5" maxLength:"500" doc:"Where the patient exercises, to give to 113"`
	}
}

type trainingAddressBody struct {
	Address string `json:"address"`
}

// setTrainingAddress is needed before any exercise is shown at home.
func (f *Feature) setTrainingAddress(
	ctx context.Context, acc *ent.Account, in *TrainingAddressInput,
) (*rest.Body[trainingAddressBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.PatientsUpdate); err != nil {
		return nil, err
	}
	address := strings.TrimSpace(in.Body.Address)
	if address == "" {
		return nil, rest.Invalid("address", "Nhập địa chỉ nơi người bệnh tập.")
	}
	err := f.InTx(ctx, func(db *ent.Client) error {
		person, err := db.Patient.Query().Where(patient.IDEQ(in.ID.ID)).ForUpdate().Only(ctx)
		// Sent twice: nothing changes, so nothing is logged again.
		if err != nil || (person.TrainingAddress != nil && *person.TrainingAddress == address) {
			return err
		}
		if err := person.Update().SetTrainingAddress(address).Exec(ctx); err != nil {
			return err
		}
		entry := audit.By(acc.ID, "patient.training_address_set")
		entry.PatientID, entry.OccurredAt = &in.ID.ID, f.Now()
		return entry.On("patient", in.ID.ID).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(trainingAddressBody{address})
}
