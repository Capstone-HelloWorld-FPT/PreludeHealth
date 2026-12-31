package bookings

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type CoverInput struct {
	rest.ID
	Body struct {
		DoctorID int64 `json:"doctor_id"`
	}
}

// cover has another doctor see the patient once. The main doctor stays the same.
func (f *Feature) cover(ctx context.Context, acc *ent.Account, in *CoverInput) (*rest.Body[visitBody], error) {
	actor, cs, err := f.openVisit(ctx, acc, in.ID.ID, reception,
		care.Party{Relation: care.Staff, Permission: rbac.AppointmentsCoversAssign})
	if err != nil {
		return nil, err
	}
	doctorID := in.Body.DoctorID
	return f.changeVisit(ctx, cs, in.ID.ID, func(db *ent.Client, v *ent.Visit) error {
		if v.CoveringDoctorID != nil && *v.CoveringDoctorID == doctorID {
			return nil
		}
		if err := requireBooked(v); err != nil {
			return err
		}
		mayTreat, err := isDoctorFor(ctx, db, doctorID, cs.Patient)
		if err != nil {
			return err
		}
		if !mayTreat || doctorID == v.DoctorID {
			return rest.Invalid("doctor_id", "Bác sĩ này không thể khám thay cho lịch khám này.")
		}
		if err := care.RequireRegistration(ctx, db, doctorID, care.DateOf(*v.StartsAt)); err != nil {
			return err
		}
		isWorking, err := f.Shifts.HoldCover(ctx, db, doctorID, *v.StartsAt)
		if err != nil {
			return err
		}
		if !isWorking {
			return rest.Refuse("shift_not_confirmed", "Bác sĩ này chưa có ca làm việc đã chốt vào thời điểm đó.")
		}

		if err := v.Update().SetCoveringDoctorID(doctorID).SetPatientChoice(visit.PatientChoiceWaiting).Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "visit.covered", "visit", v.ID); err != nil {
			return err
		}
		about := care.About{VisitID: v.ID}
		if err := f.FinishCalls(ctx, db, about, acc.ID, calltask.KindRebook); err != nil {
			return err
		}
		isSoon, err := f.isSoon(ctx, db, *v.StartsAt)
		if err != nil {
			return err
		}
		err = f.TellOrCall(ctx, db, cs.Patient, care.Notice{
			Type: "visit.choose_day", Title: "Bác sĩ khám thay",
			Body: "Bác sĩ của bạn vắng hôm đó. Mở ứng dụng để giữ ngày với bác sĩ khám thay hoặc dời ngày. Không trả lời là giữ ngày.",
		}, isSoon, calltask.KindChooseDay, about)
		if err != nil {
			return err
		}
		return f.tellCoverChanged(ctx, db, v.DoctorID, doctorID, care.Or0(v.CoveringDoctorID))
	})
}

func (f *Feature) tellCoverChanged(ctx context.Context, db *ent.Client, doctorIDs ...int64) error {
	return f.Tell(ctx, db, care.Notice{
		Type: "visit.covering", Title: "Khám thay",
		Body: "Một lần khám có bác sĩ khám thay hoặc đổi lựa chọn. Mở ứng dụng để xem.",
	}, doctorIDs...)
}

type ChooseInput struct {
	rest.ID
	Body struct {
		Choice string `json:"choice" enum:"keep_day,reschedule"`
	}
}

// choose is the patient's answer, or what they told the reception on the phone. The visit moves only when somebody picks
// a new time; until then the old booking stands.
func (f *Feature) choose(ctx context.Context, acc *ent.Account, in *ChooseInput) (*rest.Body[visitBody], error) {
	actor, cs, err := f.openVisit(ctx, acc, in.ID.ID, reception, decider)
	if err != nil {
		return nil, err
	}
	choice := visit.PatientChoice(in.Body.Choice)
	return f.changeVisit(ctx, cs, in.ID.ID, func(db *ent.Client, v *ent.Visit) error {
		if v.PatientChoice != nil && *v.PatientChoice == choice {
			return nil
		}
		if err := requireBooked(v); err != nil {
			return err
		}
		if v.PatientChoice == nil || !v.StartsAt.After(f.Now()) {
			return rest.Refuse("wrong_state", "Không có lựa chọn nào cần xác nhận cho lịch khám này.")
		}
		if err := v.Update().SetPatientChoice(choice).Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "visit.day_chosen", "visit", v.ID); err != nil {
			return err
		}
		about := care.About{VisitID: v.ID}
		if err := f.FinishCalls(ctx, db, about, acc.ID, calltask.KindChooseDay); err != nil {
			return err
		}
		// Close to the visit the patient can't pick a time themselves, so the reception phones them. A call that is
		// already open keeps its place in their list.
		if choice == visit.PatientChoiceReschedule {
			err = f.AskToCall(ctx, db, v.PatientID, calltask.KindRebook, about)
		} else {
			err = f.FinishCalls(ctx, db, about, acc.ID, calltask.KindRebook)
		}
		if err != nil {
			return err
		}
		return f.tellCoverChanged(ctx, db, v.DoctorID, care.Or0(v.CoveringDoctorID))
	})
}
