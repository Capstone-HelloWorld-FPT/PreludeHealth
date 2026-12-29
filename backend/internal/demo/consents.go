package demo

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
)

type Consents struct {
	care.Consents
	DecisionMakers   care.DecisionMakers
	EveryoneAgreedTo []string
}

func (c Consents) Agrees(ctx context.Context, db *ent.Client, patientID uuid.UUID, purpose care.Purpose) (bool, error) {
	isRecordedByTheReception := purpose == care.UseAppPurpose
	if isRecordedByTheReception {
		return c.Consents.Agrees(ctx, db, patientID, purpose)
	}
	if !slices.Contains(c.EveryoneAgreedTo, string(purpose)) {
		return false, nil
	}
	maker, err := c.DecisionMakers.For(ctx, db, patientID)
	if err != nil {
		return false, err
	}
	return maker.MayConsentToData, nil
}
