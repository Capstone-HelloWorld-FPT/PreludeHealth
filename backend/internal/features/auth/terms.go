package auth

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/rest"
)

// TermsVersion is the text at /terms on the web.
// shortcut: one version, written in the code and asked for only at sign-up and activation; BE-45 publishes versions and
// asks again.
const TermsVersion = "1"

func errTermsNotAccepted() error {
	return rest.Invalid("accepts_terms", "Hãy đọc và đồng ý điều khoản sử dụng.")
}

// mustAcceptTerms: patients and whoever represents them do, staff don't.
func mustAcceptTerms(ctx context.Context, db *ent.Client, accountID int64) (bool, error) {
	isPatient, err := db.Patient.Query().Where(patient.AccountIDEQ(accountID)).Exist(ctx)
	if err != nil || isPatient {
		return isPatient, err
	}
	return db.Representative.Query().Where(representative.AccountIDEQ(accountID), representative.EndedAtIsNil()).Exist(ctx)
}
