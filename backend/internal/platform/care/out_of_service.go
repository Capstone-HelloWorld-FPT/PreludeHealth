package care

import (
	"context"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/staffleave"
)

// OutOfService is true when nobody may book the account for that day: their service is suspended while they leave, or
// their licence has run out.
func OutOfService(ctx context.Context, db *ent.Client, accountID int64, day time.Time) (bool, error) {
	isSuspended, err := db.StaffLeave.Query().Where(
		staffleave.AccountIDEQ(accountID), staffleave.SuspendedAtNotNil(), staffleave.CancelledAtIsNil(),
	).Exist(ctx)
	if err != nil || isSuspended {
		return isSuspended, err
	}
	return db.Doctor.Query().Where(doctor.AccountIDEQ(accountID), doctor.LicenseExpiresOnLT(DateOf(day))).Exist(ctx)
}
