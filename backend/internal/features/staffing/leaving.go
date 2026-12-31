package staffing

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/staffleave"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type LeaveDTO struct {
	ID          uuid.UUID  `json:"id"`
	LastDay     string     `json:"last_day" format:"date"`
	Note        *string    `json:"note"`
	SuspendedAt *time.Time `json:"suspended_at" doc:"Set while nobody may book them"`
	CompletedAt *time.Time `json:"completed_at"`
}

type leaveBody struct {
	Leave LeaveDTO `json:"leave"`
}

func toLeaveDTO(l *ent.StaffLeave) LeaveDTO {
	return LeaveDTO{ID: l.ID, LastDay: *care.Day(&l.LastDay), Note: l.Note, SuspendedAt: l.SuspendedAt, CompletedAt: l.CompletedAt}
}

type LeaveInput struct {
	AccountID
	Body struct {
		LastDay string `json:"last_day" format:"date"`
		Note    string `json:"note,omitempty" maxLength:"500"`
	}
}

func openLeave(ctx context.Context, db *ent.Client, accountID int64) (*ent.StaffLeave, error) {
	row, err := db.StaffLeave.Query().
		Where(staffleave.AccountIDEQ(accountID), staffleave.CancelledAtIsNil(), staffleave.CompletedAtIsNil()).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

// changeLeave locks the account, so two requests about one person wait for each other.
func (f *Feature) changeLeave(
	ctx context.Context, acc *ent.Account, accountID int64, change func(db *ent.Client, open *ent.StaffLeave) (*ent.StaffLeave, error),
) (*rest.Body[leaveBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	var row *ent.StaffLeave
	err := f.InTx(ctx, func(db *ent.Client) error {
		if _, err := db.Account.Query().Where(account.IDEQ(accountID)).ForUpdate().Only(ctx); err != nil {
			return err
		}
		open, err := openLeave(ctx, db, accountID)
		if err != nil {
			return err
		}
		row, err = change(db, open)
		return err
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(leaveBody{toLeaveDTO(row)})
}

func recordLeave(ctx context.Context, db *ent.Client, by int64, action string, accountID int64) error {
	return audit.By(by, action).On("account", accountID).Record(ctx, db)
}

var errNotLeaving = rest.Refuse("wrong_state", "Nhân viên này chưa được ghi là sắp nghỉ.")

func (f *Feature) startLeave(ctx context.Context, acc *ent.Account, in *LeaveInput) (*rest.Body[leaveBody], error) {
	return f.changeLeave(ctx, acc, in.Account, func(db *ent.Client, open *ent.StaffLeave) (*ent.StaffLeave, error) {
		day, note := care.ParseDay(in.Body.LastDay), strings.TrimSpace(in.Body.Note)
		if open != nil {
			update := open.Update().SetLastDay(day)
			if note != "" {
				update.SetNote(note)
			}
			if open.LastDay.Equal(day) && (note == "" || open.Note != nil && *open.Note == note) {
				return open, nil
			}
			row, err := update.Save(ctx)
			if err != nil {
				return nil, err
			}
			return row, recordLeave(ctx, db, acc.ID, "staff.leave_changed", in.Account)
		}
		create := db.StaffLeave.Create().SetAccountID(in.Account).SetLastDay(day).SetCreatedBy(acc.ID).SetCreatedAt(f.Now())
		if note != "" {
			create.SetNote(note)
		}
		row, err := create.Save(ctx)
		if err != nil {
			return nil, err
		}
		return row, recordLeave(ctx, db, acc.ID, "staff.leave_started", in.Account)
	})
}

// suspendService stops new bookings of somebody whose work nobody has taken over yet. What is booked stays listed.
func (f *Feature) suspendService(ctx context.Context, acc *ent.Account, in *AccountID) (*rest.Body[leaveBody], error) {
	return f.changeLeave(ctx, acc, in.Account, func(db *ent.Client, open *ent.StaffLeave) (*ent.StaffLeave, error) {
		if open == nil {
			return nil, errNotLeaving
		}
		if open.SuspendedAt != nil {
			return open, nil
		}
		row, err := open.Update().SetSuspendedAt(f.Now()).Save(ctx)
		if err != nil {
			return nil, err
		}
		return row, recordLeave(ctx, db, acc.ID, "staff.service_suspended", in.Account)
	})
}

// completeLeave ends the Work part of the account. The person's own records, the logs and what they wrote stay.
func (f *Feature) completeLeave(ctx context.Context, acc *ent.Account, in *AccountID) (*rest.Body[leaveBody], error) {
	return f.changeLeave(ctx, acc, in.Account, func(db *ent.Client, open *ent.StaffLeave) (*ent.StaffLeave, error) {
		if open == nil {
			return nil, errNotLeaving
		}
		work, err := f.openWorkOf(ctx, db, in.Account)
		if err != nil {
			return nil, err
		}
		if work.count() > 0 {
			return nil, rest.Refuse("work_left", "Còn việc chưa chuyển giao. Hãy chuyển hết rồi mới hoàn tất.")
		}
		row, err := open.Update().SetCompletedAt(f.Now()).SetSuspendedAt(f.Now()).Save(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := db.AccountRole.Delete().Where(accountrole.AccountIDEQ(in.Account)).Exec(ctx); err != nil {
			return nil, err
		}
		if _, err := db.TherapistSkill.Delete().Where(therapistskill.TherapistIDEQ(in.Account)).Exec(ctx); err != nil {
			return nil, err
		}
		if err := db.Doctor.Update().Where(doctor.AccountIDEQ(in.Account)).SetMaxPatients(0).Exec(ctx); err != nil {
			return nil, err
		}
		err = db.Shift.Update().Where(shift.AccountIDEQ(in.Account), shift.CancelledAtIsNil(), shift.StartsAtGT(f.Now())).
			SetCancelledAt(f.Now()).Exec(ctx)
		if err != nil {
			return nil, err
		}
		return row, recordLeave(ctx, db, acc.ID, "staff.leave_completed", in.Account)
	})
}

// cancelLeave is for somebody who stays after all.
func (f *Feature) cancelLeave(ctx context.Context, acc *ent.Account, in *AccountID) (*rest.Body[leaveBody], error) {
	return f.changeLeave(ctx, acc, in.Account, func(db *ent.Client, open *ent.StaffLeave) (*ent.StaffLeave, error) {
		if open == nil {
			return nil, errNotLeaving
		}
		row, err := open.Update().SetCancelledAt(f.Now()).Save(ctx)
		if err != nil {
			return nil, err
		}
		return row, recordLeave(ctx, db, acc.ID, "staff.leave_cancelled", in.Account)
	})
}
