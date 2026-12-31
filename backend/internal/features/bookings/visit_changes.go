package bookings

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// changeVisit runs change on the visit while nobody else can change it.
func (f *Feature) changeVisit(
	ctx context.Context, cs *care.Case, id uuid.UUID, change func(db *ent.Client, v *ent.Visit) error,
) (*rest.Body[visitBody], error) {
	err := f.InTx(ctx, func(db *ent.Client) error {
		// The episode comes first, as everywhere, so a change of main doctor waits for this one.
		if cs.Episode != nil {
			if err := cs.Lock(ctx, db); err != nil {
				return err
			}
		}
		v, err := db.Visit.Query().Where(visit.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		return change(db, v)
	})
	if err != nil {
		return nil, err
	}
	return f.showVisit(ctx, id)
}

func requireBooked(v *ent.Visit) error {
	if v.Status == visit.StatusBooked {
		return nil
	}
	return rest.Refuse("wrong_state", "Chỉ lịch khám đã đặt mới có thể thay đổi.")
}

// moveVisit keeps the visit's ID, and keeps the old time as a cancelled visit that this one replaces.
func (f *Feature) moveVisit(ctx context.Context, acc *ent.Account, in *MoveInput) (*rest.Body[visitBody], error) {
	actor, cs, err := f.openVisit(ctx, acc, in.ID.ID, mainDoctor, reception, decider)
	if err != nil {
		return nil, err
	}
	return f.changeVisit(ctx, cs, in.ID.ID, func(db *ent.Client, v *ent.Visit) error {
		if v.Status == visit.StatusBooked && *v.ShiftID == in.Body.ShiftID && v.StartsAt.Equal(in.Body.StartsAt) {
			return nil
		}
		wasPlanned := v.Status == visit.StatusPlanned
		if !wasPlanned {
			if err := requireBooked(v); err != nil {
				return err
			}
			if err := f.requireInTime(ctx, db, actor, *v.StartsAt); err != nil {
				return err
			}
		}
		slot, err := f.hold(ctx, db, in.Body)
		if err != nil {
			return err
		}
		// After a change of main doctor, the new one sees the patient.
		doctorID := v.DoctorID
		if cs.Episode != nil {
			if err := cs.RequireOpen(); err != nil {
				return err
			}
			current, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
			if err != nil {
				return err
			}
			if current != 0 {
				doctorID = current
			}
		}
		if slot.AccountID != doctorID {
			return errNotMainDoctorsShift()
		}
		day := care.DateOf(slot.StartsAt)
		if !actor.Is(care.MainDoctor) && !isNearDue(v, day) {
			return rest.Refuse("outside_tolerance", "Ngày này quá xa so với ngày bác sĩ đã chọn.")
		}

		update := v.Update().SetStatus(visit.StatusBooked).SetDoctorID(slot.AccountID).SetShiftID(slot.ShiftID).
			SetStartsAt(slot.StartsAt).SetEndsAt(slot.EndsAt).ClearCoveringDoctorID().ClearPatientChoice()
		if !wasPlanned {
			oldTime, err := f.keepOldTime(ctx, db, acc.ID, v)
			if err != nil {
				return err
			}
			update.SetReplacesVisitID(oldTime)
		}
		if actor.Is(care.MainDoctor) {
			update.SetDueFrom(day).SetDueUntil(day)
		}
		moved, err := update.Save(ctx)
		if err != nil {
			return err
		}
		action := "visit.moved"
		if wasPlanned {
			action = "visit.booked"
		}
		if err := f.Log(ctx, db, actor, cs, action, "visit", v.ID); err != nil {
			return err
		}
		err = f.FinishCalls(ctx, db, care.About{VisitID: v.ID}, acc.ID,
			calltask.KindBookPlanned, calltask.KindRebook, calltask.KindChooseDay)
		if err != nil {
			return err
		}
		err = f.tellAboutVisit(ctx, db, actor, cs.Patient, moved, "Lịch khám đã đổi", v.DoctorID, care.Or0(v.CoveringDoctorID))
		if err != nil || wasPlanned {
			return err
		}
		return f.offerSlot(ctx, db, waitsForVisit, care.Or0(v.ShiftID), v.DoctorID, *v.StartsAt, cs.Patient.ID)
	})
}

// isNearDue: everybody but the main doctor stays near the day the doctor chose.
func isNearDue(v *ent.Visit, day time.Time) bool {
	if v.DueFrom == nil || v.DueUntil == nil || v.ToleranceDays == nil {
		return true
	}
	return !day.Before(v.DueFrom.AddDate(0, 0, -*v.ToleranceDays)) && !day.After(v.DueUntil.AddDate(0, 0, *v.ToleranceDays))
}

func (f *Feature) keepOldTime(ctx context.Context, db *ent.Client, accountID int64, v *ent.Visit) (uuid.UUID, error) {
	// The chain continues through the copy, and each visit is replaced only once.
	if err := v.Update().ClearReplacesVisitID().Exec(ctx); err != nil {
		return uuid.Nil, err
	}
	old, err := db.Visit.Create().SetPatientID(v.PatientID).SetNillableEpisodeID(v.EpisodeID).SetDoctorID(v.DoctorID).
		SetNillableCoveringDoctorID(v.CoveringDoctorID).SetKind(v.Kind).SetNillableShiftID(v.ShiftID).
		SetNillableStartsAt(v.StartsAt).SetNillableEndsAt(v.EndsAt).SetNillablePatientChoice(v.PatientChoice).
		SetStatus(visit.StatusCancelled).SetCancelReason(visit.CancelReasonRescheduled).SetCancelledBy(accountID).
		SetCancelledAt(f.Now()).SetNillableReplacesVisitID(v.ReplacesVisitID).SetCreatedBy(v.CreatedBy).
		Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	return old.ID, nil
}

func (f *Feature) cancelVisit(ctx context.Context, acc *ent.Account, in *CancelInput) (*rest.Body[visitBody], error) {
	actor, cs, err := f.openVisit(ctx, acc, in.ID.ID, mainDoctor, reception, decider)
	if err != nil {
		return nil, err
	}
	if err := requireOwnReason(actor, in.Body.Reason); err != nil {
		return nil, err
	}
	return f.changeVisit(ctx, cs, in.ID.ID, func(db *ent.Client, v *ent.Visit) error {
		if v.Status == visit.StatusCancelled {
			return nil
		}
		if v.Status != visit.StatusPlanned {
			if err := requireBooked(v); err != nil {
				return err
			}
			if err := f.requireInTime(ctx, db, actor, *v.StartsAt); err != nil {
				return err
			}
		}
		cancelled, err := v.Update().SetStatus(visit.StatusCancelled).SetCancelReason(visit.CancelReason(in.Body.Reason)).
			SetNillableCancelNote(in.Body.Note).SetCancelledBy(acc.ID).SetCancelledAt(f.Now()).Save(ctx)
		if err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "visit.cancelled", "visit", v.ID); err != nil {
			return err
		}
		if err := f.FinishCalls(ctx, db, care.About{VisitID: v.ID}, acc.ID); err != nil {
			return err
		}
		if err := f.tellAboutVisit(ctx, db, actor, cs.Patient, cancelled, "Lịch khám đã hủy"); err != nil || v.StartsAt == nil {
			return err
		}
		return f.offerSlot(ctx, db, waitsForVisit, care.Or0(v.ShiftID), v.DoctorID, *v.StartsAt, cs.Patient.ID)
	})
}

// checkIn keeps the day when the patient never answered about the covering doctor.
func (f *Feature) checkIn(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[visitBody], error) {
	actor, cs, err := f.openVisit(ctx, acc, in.ID, reception)
	if err != nil {
		return nil, err
	}
	return f.changeVisit(ctx, cs, in.ID, func(db *ent.Client, v *ent.Visit) error {
		if v.Status == visit.StatusCheckedIn {
			return nil
		}
		if err := requireBooked(v); err != nil {
			return err
		}
		if !care.DateOf(*v.StartsAt).Equal(f.Today()) {
			return rest.Refuse("wrong_state", "Lịch khám này không phải hôm nay.")
		}
		update := v.Update().SetStatus(visit.StatusCheckedIn).SetCheckedInAt(f.Now())
		if v.PatientChoice != nil {
			update.SetPatientChoice(visit.PatientChoiceKeepDay)
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "visit.checked_in", "visit", v.ID); err != nil {
			return err
		}
		return f.FinishCalls(ctx, db, care.About{VisitID: v.ID}, acc.ID, calltask.KindChooseDay)
	})
}
