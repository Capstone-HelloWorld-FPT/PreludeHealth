package auth

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/features/terms"
	"preludehealth/backend/internal/platform/rest"
)

func errTermsNotAccepted() error {
	return rest.Invalid("accepts_terms", "Hãy đọc và đồng ý điều khoản sử dụng.")
}

// acceptTerms stores that they accepted the version in force at sign-up or activation. The terms slice asks again later.
func (f *Feature) acceptTerms(ctx context.Context, db *ent.Client, accountID int64) error {
	current, err := terms.InForce(ctx, db, f.Now())
	if err != nil {
		return err
	}
	return terms.Accept(ctx, db, accountID, current.VersionNo, f.Now())
}

// mustAcceptTerms: patients and whoever represents them do, staff don't.
func mustAcceptTerms(ctx context.Context, db *ent.Client, accountID int64) (bool, error) {
	isPatient, err := db.Patient.Query().Where(patient.AccountIDEQ(accountID)).Exist(ctx)
	if err != nil || isPatient {
		return isPatient, err
	}
	return db.Representative.Query().Where(representative.AccountIDEQ(accountID), representative.EndedAtIsNil()).Exist(ctx)
}
