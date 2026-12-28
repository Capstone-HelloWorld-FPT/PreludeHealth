package bookings

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/settings"
)

// askWhenWeekHasShift has the patient phoned to pick a time once their planned week has a confirmed shift.
func (f *Feature) askWhenWeekHasShift(ctx context.Context, db *ent.Client, v *ent.Visit) (bool, error) {
	hasShift, err := f.Shifts.HasShiftInWeek(ctx, db, v.DoctorID, *v.PlannedWeek)
	if err != nil || !hasShift {
		return false, err
	}
	return true, f.AskToCall(ctx, db, v.PatientID, calltask.KindBookPlanned, care.About{VisitID: v.ID})
}

// CheckPlanned looks at the visits that only have a week. The reception phones those whose week got a shift; the doctor
// and whoever arranges covers hear about a week that comes close without one.
func (f *Feature) CheckPlanned(ctx context.Context) error {
	planned, err := f.DB.Visit.Query().Where(visit.StatusEQ(visit.StatusPlanned)).IDs(ctx)
	if err != nil {
		return err
	}
	days, isSet, err := settings.NumberIfSet(ctx, f.DB, "follow_up_plan_alert_days")
	if err != nil {
		return err
	}
	for _, id := range planned {
		err := f.InTx(ctx, func(db *ent.Client) error {
			v, err := db.Visit.Query().Where(visit.IDEQ(id)).ForUpdate().Only(ctx)
			if err != nil || v.Status != visit.StatusPlanned {
				return err
			}
			isAsked, err := db.CallTask.Query().Where(calltask.VisitIDEQ(id), calltask.KindEQ(calltask.KindBookPlanned)).Exist(ctx)
			if err != nil || isAsked {
				return err
			}
			hasShift, err := f.askWhenWeekHasShift(ctx, db, v)
			isClose := isSet && !v.PlannedWeek.After(f.Today().AddDate(0, 0, days))
			if err != nil || hasShift || !isClose || v.PlanAlertedAt != nil {
				return err
			}
			if err := v.Update().SetPlanAlertedAt(f.Now()).Exec(ctx); err != nil {
				return err
			}
			told, err := f.HolderIDs(ctx, db, rbac.AppointmentsCoversAssign)
			if err != nil {
				return err
			}
			return f.Tell(ctx, db, care.Notice{
				Type: "visit.no_shift", Title: "Chưa có ca cho tuần tái khám",
				Body: "Sắp tới tuần tái khám dự kiến mà chưa chốt ca. Mở ứng dụng để xem.",
			}, append(told, v.DoctorID)...)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
