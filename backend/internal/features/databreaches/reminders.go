package databreaches

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/databreach"
	"preludehealth/backend/internal/platform/care"
)

const (
	// notifyWithin is how soon the authority and the patients must hear about a leak.
	notifyWithin = 72 * time.Hour
	// reportAttackWithin is how soon the authority must hear about an attack on the system.
	reportAttackWithin = 24 * time.Hour
)

// Remind reminds whoever follows up leaks of every deadline that nobody recorded as met.
func (f *Feature) Remind(ctx context.Context) error {
	open, err := f.DB.DataBreach.Query().Where(databreach.Or(
		databreach.And(databreach.IsAttackEQ(true), databreach.AttackReportedAtIsNil(), databreach.AttackRemindersSentLT(2)),
		databreach.And(databreach.AuthorityNotifiedAtIsNil(), databreach.AuthorityRemindersSentLT(2)),
		databreach.And(databreach.PatientsNotifiedAtIsNil(), databreach.PatientRemindersSentLT(2)),
	)).IDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range open {
		if err := f.InTx(ctx, func(db *ent.Client) error { return f.remindOf(ctx, db, id) }); err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) remindOf(ctx context.Context, db *ent.Client, id uuid.UUID) error {
	breach, err := db.DataBreach.Query().Where(databreach.IDEQ(id)).ForUpdate().Only(ctx)
	if err != nil {
		return err
	}
	now := f.Now()
	update := breach.Update()
	var late []string
	if due := remindersDue(breach.DetectedAt, reportAttackWithin, now); breach.IsAttack && breach.AttackReportedAt == nil && due > breach.AttackRemindersSent {
		update.SetAttackRemindersSent(due)
		late = append(late, "báo cơ quan về vụ tấn công (24 giờ)")
	}
	due := remindersDue(breach.DetectedAt, notifyWithin, now)
	if breach.AuthorityNotifiedAt == nil && due > breach.AuthorityRemindersSent {
		update.SetAuthorityRemindersSent(due)
		late = append(late, "báo cơ quan chuyên trách (72 giờ)")
	}
	if breach.PatientsNotifiedAt == nil && due > breach.PatientRemindersSent {
		update.SetPatientRemindersSent(due)
		late = append(late, "báo người bệnh (72 giờ)")
	}
	if len(late) == 0 {
		return nil
	}
	if err := update.Exec(ctx); err != nil {
		return err
	}
	return f.tellFollowers(ctx, db, care.Notice{
		Type: "data_breach.deadline", Title: "Nhắc hạn xử lý lộ dữ liệu",
		Body: "Chưa ghi nhận: " + strings.Join(late, ", ") + ".",
	})
}

// remindersDue is one when half the time is gone, and two when it's over. The clock never stops for days off.
func remindersDue(detectedAt time.Time, within time.Duration, now time.Time) int {
	switch passed := now.Sub(detectedAt); {
	case passed >= within:
		return 2
	case passed >= within/2:
		return 1
	default:
		return 0
	}
}
