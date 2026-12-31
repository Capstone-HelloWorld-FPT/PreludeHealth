package patients

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/rest"
)

// Consents is care.Consents on what the reception recorded. The fields are for signing codes (signing_codes.go).
type Consents struct {
	// DB counts wrong codes outside the caller's transaction, which a wrong code rolls back.
	DB      *ent.Client
	Clock   func() time.Time
	Mailer  *mailer.Sender
	CodeTTL time.Duration
}

func (Consents) UsesApp(ctx context.Context, db *ent.Client, patientID uuid.UUID) (bool, error) {
	return db.Patient.Query().Where(patient.IDEQ(patientID), patient.AppAgreedAtNotNil()).Exist(ctx)
}

func (c Consents) Agrees(ctx context.Context, db *ent.Client, patientID uuid.UUID, purpose care.Purpose) (bool, error) {
	if purpose != care.UseAppPurpose {
		return false, rest.NotConnected("đồng ý từng mục đích")
	}
	return c.UsesApp(ctx, db, patientID)
}

// Caregivers is care.Caregivers. A patient can't open their record to anybody yet, so nobody sees it.
type Caregivers struct{}

func (Caregivers) WhoMaySee(context.Context, *ent.Client, uuid.UUID, care.Group) ([]int64, error) {
	return nil, nil
}

func (Caregivers) LinksOf(context.Context, *ent.Client, int64) ([]care.CaregiverLink, error) {
	return nil, nil
}

func (Caregivers) LinkedTo(context.Context, *ent.Client, uuid.UUID) ([]int64, error) {
	return nil, nil
}
