package patients

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// Consents is care.Consents on what the reception recorded.
type Consents struct{}

func (Consents) UsesApp(ctx context.Context, db *ent.Client, patientID uuid.UUID) (bool, error) {
	return db.Patient.Query().Where(patient.IDEQ(patientID), patient.AppAgreedAtNotNil()).Exist(ctx)
}

func (Consents) UseSigningCode(context.Context, *ent.Client, uuid.UUID, string) (bool, error) {
	return false, rest.NotConnected("mã ký xác nhận")
}

// DecisionMakers is care.DecisionMakers: a representative who was named, else the relative who signs for now, else the
// patient.
type DecisionMakers struct{}

func (DecisionMakers) For(ctx context.Context, db *ent.Client, patientID uuid.UUID) (care.DecisionMaker, error) {
	named, err := db.Representative.Query().Where(representative.PatientIDEQ(patientID), representative.EndedAtIsNil()).
		Order(ent.Desc(representative.FieldID)).First(ctx)
	if err == nil {
		return care.DecisionMaker{Kind: care.RepresentativeDecides, RepresentativeID: named.ID}, nil
	}
	if !ent.IsNotFound(err) {
		return care.DecisionMaker{}, err
	}
	hasContact, err := db.Patient.Query().Where(patient.IDEQ(patientID), patient.ContactNameNotNil()).Exist(ctx)
	if err != nil {
		return care.DecisionMaker{}, err
	}
	if hasContact {
		return care.DecisionMaker{Kind: care.TemporarySignerDecides}, nil
	}
	return care.DecisionMaker{Kind: care.PatientDecides}, nil
}

// Caregivers is care.Caregivers. A patient can't open their record to anybody yet, so nobody sees it.
type Caregivers struct{}

func (Caregivers) WhoMaySee(context.Context, *ent.Client, uuid.UUID, care.Group) ([]int64, error) {
	return nil, nil
}
