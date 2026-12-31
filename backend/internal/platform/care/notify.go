package care

import (
	"context"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/settings"
)

// Notice is shown inside the application. It never names a diagnosis, an exercise, a result, a password or a code.
type Notice struct {
	// Type is such as roadmap.approved, so the application can open the right screen.
	Type  string
	Title string
	Body  string
}

// Tell tells each account once, and nobody sees it before the caller's transaction commits. It skips 0, which stands for nobody.
func (c *Clinic) Tell(ctx context.Context, db *ent.Client, n Notice, accountIDs ...int64) error {
	ids := slices.DeleteFunc(slices.Compact(slices.Sorted(slices.Values(accountIDs))), func(id int64) bool { return id == 0 })
	now := c.Now()
	return db.Notification.MapCreateBulk(ids, func(create *ent.NotificationCreate, i int) {
		create.SetAccountID(ids[i]).SetType(n.Type).SetTitle(n.Title).SetBody(n.Body).SetCreatedAt(now)
	}).Exec(ctx)
}

// TellHolders tells everybody who holds any of the permissions.
func (c *Clinic) TellHolders(ctx context.Context, db *ent.Client, n Notice, anyOf ...rbac.Permission) error {
	ids, err := c.HolderIDs(ctx, db, anyOf...)
	if err != nil {
		return err
	}
	return c.Tell(ctx, db, n, ids...)
}

// HolderIDs are the accounts that hold any of the permissions.
func (c *Clinic) HolderIDs(ctx context.Context, db *ent.Client, anyOf ...rbac.Permission) ([]int64, error) {
	holders, err := c.Checker.In(db).Holders(ctx, anyOf...)
	ids := make([]int64, len(holders))
	for i, holder := range holders {
		ids[i] = holder.ID
	}
	return ids, err
}

// TellPatientSide tells whoever decides for the patient, and the caregivers who may see this group. It returns whether
// the decider was reached; if not, somebody has to phone them. A locked account reaches nobody.
func (c *Clinic) TellPatientSide(
	ctx context.Context, db *ent.Client, patient *ent.Patient, group Group, n Notice,
) (bool, error) {
	if isDead, err := isReportedDead(ctx, db, patient); err != nil || isDead {
		return isDead, err
	}
	if uses, err := c.Consents.UsesApp(ctx, db, patient.ID); err != nil || !uses {
		return false, err
	}
	decider, _, err := c.decider(ctx, db, patient)
	if err != nil {
		return false, err
	}
	caregivers, err := c.Caregivers.WhoMaySee(ctx, db, patient.ID, group)
	if err != nil {
		return false, err
	}
	isReached, err := IsActive(ctx, db, decider)
	if err != nil {
		return false, err
	}
	return isReached, c.Tell(ctx, db, n, slices.Concat(caregivers, []int64{decider})...)
}

// RemindersDue is how many reminders are due today for work that has waited since then: at most two. Without the
// clinic's number nobody is reminded.
func (c *Clinic) RemindersDue(ctx context.Context, since time.Time) (int, error) {
	days, isSet, err := settings.NumberIfSet(ctx, c.DB, "pending_reminder_working_days")
	if err != nil || !isSet {
		return 0, err
	}
	due := 0
	for reminder := 1; reminder <= 2; reminder++ {
		deadline, err := c.AfterWorkingDays(ctx, c.DB, ClinicDeadline, DateOf(since), days*reminder)
		if err != nil {
			return 0, err
		}
		if c.IsOverdue(deadline) {
			due = reminder
		}
	}
	return due, nil
}

// isReportedDead reads it again: once somebody died, nothing is sent to their side, and nobody is asked to phone.
func isReportedDead(ctx context.Context, db *ent.Client, person *ent.Patient) (bool, error) {
	return db.Patient.Query().Where(patient.IDEQ(person.ID), patient.ReportedDeadAtNotNil()).Exist(ctx)
}
