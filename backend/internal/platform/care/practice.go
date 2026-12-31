package care

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/practicereport"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/rest"
)

// The law's days to report who practises at the clinic to the health authority.
const (
	ReportDays            = 10
	reportLeftWorkingDays = 3
)

// RegisteredOn matches the accounts that may practise on this day: their licence, as last completed with the health
// authority, is still valid. A newer version that isn't completed yet takes nothing away.
func RegisteredOn(day time.Time) predicate.Account {
	return func(s *sql.Selector) {
		s.Where(sql.P(func(b *sql.Builder) {
			b.WriteString("EXISTS (SELECT 1 FROM practice_registrations r WHERE r.completed_on IS NOT NULL AND r.account_id = ")
			b.Ident(s.C(account.FieldID))
			b.WriteString(" AND (r.license_expires_on IS NULL OR r.license_expires_on >= ")
			b.Arg(day)
			b.WriteString(") AND NOT EXISTS (SELECT 1 FROM practice_registrations newer WHERE newer.account_id = r.account_id" +
				" AND newer.completed_on IS NOT NULL AND newer.version_no > r.version_no))")
		}))
	}
}

// PracticesInForce are the newest registrations that the health authority has completed, by account.
func PracticesInForce(ctx context.Context, db *ent.Client, accountIDs ...int64) (map[int64]*ent.PracticeRegistration, error) {
	rows, err := db.PracticeRegistration.Query().
		Where(practiceregistration.AccountIDIn(accountIDs...), practiceregistration.CompletedOnNotNil()).
		Order(ent.Asc(practiceregistration.FieldVersionNo)).All(ctx)
	inForce := make(map[int64]*ent.PracticeRegistration, len(rows))
	for _, row := range rows {
		inForce[row.AccountID] = row
	}
	return inForce, err
}

// RequireRegistration refuses to give work on this day to somebody who may not practise then.
func RequireRegistration(ctx context.Context, db *ent.Client, accountID int64, day time.Time) error {
	isRegistered, err := db.Account.Query().Where(account.IDEQ(accountID), RegisteredOn(day)).Exist(ctx)
	if err == nil && !isRegistered {
		err = rest.Refuse("not_registered", "Nhân viên này chưa hoàn tất đăng ký hành nghề, hoặc giấy phép hết hạn trước ngày đó.")
	}
	return err
}

// Practises says whether somebody is a doctor or therapist who works here now.
func Practises(ctx context.Context, db *ent.Client, accountID int64) (bool, error) {
	if works, err := StillWorks(ctx, db, accountID); err != nil || !works {
		return false, err
	}
	isDoctor, err := db.Doctor.Query().Where(doctor.AccountIDEQ(accountID)).Exist(ctx)
	if err != nil || isDoctor {
		return isDoctor, err
	}
	return db.TherapistSkill.Query().Where(therapistskill.TherapistIDEQ(accountID)).Exist(ctx)
}

// OweReport notes that the clinic has to tell the health authority. One report covers every change before it is sent, by
// the earliest of their deadlines. Without a deadline nobody is reminded.
func (c *Clinic) OweReport(
	ctx context.Context, db *ent.Client, accountID int64, kind practicereport.Kind, dueOn *time.Time,
) error {
	open, err := db.PracticeReport.Query().Where(practicereport.AccountIDEQ(accountID),
		practicereport.KindNEQ(practicereport.KindLeft), practicereport.ReportedOnIsNil()).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	if open == nil || kind == practicereport.KindLeft {
		return db.PracticeReport.Create().SetAccountID(accountID).SetKind(kind).SetNillableDueOn(dueOn).
			SetCreatedAt(c.Now()).Exec(ctx)
	}
	if dueOn != nil && (open.DueOn == nil || dueOn.Before(*open.DueOn)) {
		return open.Update().SetDueOn(*dueOn).Exec(ctx)
	}
	return nil
}

// PractisingChanged notes the report owed once somebody registered stops practising here, or comes back. Call it in the
// transaction of the change, with what Practises said before it.
func (c *Clinic) PractisingChanged(ctx context.Context, db *ent.Client, accountID int64, practised bool) error {
	practises, err := Practises(ctx, db, accountID)
	if err != nil || practises == practised {
		return err
	}
	if !practises {
		isRegistered, err := db.PracticeRegistration.Query().Where(practiceregistration.AccountIDEQ(accountID)).Exist(ctx)
		if err != nil || !isRegistered {
			return err
		}
		dueOn, err := c.AfterWorkingDays(ctx, db, LegalDeadline, c.Today(), reportLeftWorkingDays)
		if err != nil {
			return err
		}
		return c.OweReport(ctx, db, accountID, practicereport.KindLeft, &dueOn)
	}
	left, err := db.PracticeReport.Query().
		Where(practicereport.AccountIDEQ(accountID), practicereport.KindEQ(practicereport.KindLeft)).
		Order(ent.Desc(practicereport.FieldCreatedAt, practicereport.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if left.ReportedOn == nil {
		// The authority never heard that they left.
		return db.PracticeReport.DeleteOne(left).Exec(ctx)
	}
	dueOn, err := c.AfterDays(ctx, db, LegalDeadline, c.Today(), ReportDays)
	if err != nil {
		return err
	}
	return c.OweReport(ctx, db, accountID, practicereport.KindJoined, &dueOn)
}
