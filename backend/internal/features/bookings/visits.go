package bookings

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type VisitDTO struct {
	ID             uuid.UUID        `json:"id"`
	Patient        care.PatientRef  `json:"patient"`
	EpisodeID      *uuid.UUID       `json:"episode_id"`
	Doctor         care.AccountRef  `json:"doctor"`
	CoveringDoctor *care.AccountRef `json:"covering_doctor"`
	Kind           string           `json:"kind" enum:"first,follow_up,review"`
	Status         string           `json:"status" enum:"planned,booked,checked_in,completed,missed,cancelled"`
	StartsAt       *time.Time       `json:"starts_at" doc:"Null while only the week is planned"`
	EndsAt         *time.Time       `json:"ends_at"`
	PlannedWeek    *string          `json:"planned_week" format:"date" doc:"The Monday of the planned week"`
	PatientChoice  *string          `json:"patient_choice" enum:"waiting,keep_day,reschedule"`
	CancelReason   *string          `json:"cancel_reason"`
}

func (f *Feature) toVisitDTOs(ctx context.Context, visits []*ent.Visit) ([]VisitDTO, error) {
	var accounts []int64
	var patients []uuid.UUID
	for _, v := range visits {
		accounts = append(accounts, v.DoctorID, care.Or0(v.CoveringDoctorID))
		patients = append(patients, v.PatientID)
	}
	people, err := care.LoadPeople(ctx, f.DB, accounts, patients)
	out := make([]VisitDTO, len(visits))
	for i, v := range visits {
		out[i] = VisitDTO{
			ID: v.ID, Patient: people.Patient(v.PatientID), EpisodeID: v.EpisodeID, Doctor: people.Account(v.DoctorID),
			CoveringDoctor: people.Optional(v.CoveringDoctorID), Kind: string(v.Kind), Status: string(v.Status),
			StartsAt: v.StartsAt, EndsAt: v.EndsAt, PlannedWeek: care.Day(v.PlannedWeek),
			PatientChoice: (*string)(v.PatientChoice), CancelReason: (*string)(v.CancelReason),
		}
	}
	return out, err
}

type visitBody struct {
	Visit VisitDTO `json:"visit"`
}

func (f *Feature) showVisit(ctx context.Context, id uuid.UUID) (*rest.Body[visitBody], error) {
	v, err := f.DB.Visit.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return f.visitAnswer(ctx, v)
}

func (f *Feature) visitAnswer(ctx context.Context, v *ent.Visit) (*rest.Body[visitBody], error) {
	dtos, err := f.toVisitDTOs(ctx, []*ent.Visit{v})
	if err != nil {
		return nil, err
	}
	return rest.OK(visitBody{dtos[0]})
}

type VisitListInput struct {
	rest.Page
	From      string `query:"from" required:"true" format:"date"`
	To        string `query:"to" required:"true" format:"date"`
	DoctorID  int64  `query:"doctor_id"`
	PatientID string `query:"patient_id" format:"uuid"`
	Status    string `query:"status" enum:"planned,booked,checked_in,completed,missed,cancelled"`
}

type visitsBody struct {
	Visits     []VisitDTO `json:"visits" doc:"In the order they were booked, without the old times of moved visits"`
	NextCursor *string    `json:"next_cursor"`
}

// listVisits shows every visit to the reception and whoever arranges covers; to a doctor, their own patients' visits and
// those they cover.
func (f *Feature) listVisits(ctx context.Context, acc *ent.Account, in *VisitListInput) (*rest.Body[visitsBody], error) {
	from, to := care.ParseDay(in.From), care.ParseDay(in.To)
	query := f.DB.Visit.Query().Where(
		visit.Or(
			visit.And(visit.StartsAtGTE(care.StartOf(from)), visit.StartsAtLT(care.StartOf(to.AddDate(0, 0, 1)))),
			visit.And(visit.StartsAtIsNil(), visit.PlannedWeekGTE(care.MondayOf(from)), visit.PlannedWeekLTE(to)),
		),
		visit.Or(visit.CancelReasonIsNil(), visit.CancelReasonNEQ(visit.CancelReasonRescheduled)),
	).Order(ent.Asc(visit.FieldID)).Limit(in.Limit + 1)

	seesAll, err := f.Holds(ctx, acc, rbac.AppointmentsManage, rbac.AppointmentsCoversAssign)
	if err != nil {
		return nil, err
	}
	if !seesAll {
		if err := f.RequirePermission(ctx, acc, rbac.VisitsManage); err != nil {
			return nil, err
		}
		query.Where(visit.Or(
			visit.HasEpisodeWith(care.TreatsAsDoctor(acc.ID)),
			visit.And(visit.EpisodeIDIsNil(), visit.DoctorIDEQ(acc.ID)),
			visit.CoveringDoctorIDEQ(acc.ID),
		))
	}
	query.Where(visit.HasPatientWith(care.NotOwn(acc.ID)))
	if in.DoctorID != 0 {
		query.Where(visit.Or(visit.DoctorIDEQ(in.DoctorID), visit.CoveringDoctorIDEQ(in.DoctorID)))
	}
	if patientID, err := uuid.Parse(in.PatientID); err == nil {
		query.Where(visit.PatientIDEQ(patientID))
	}
	if in.Status != "" {
		query.Where(visit.StatusEQ(visit.Status(in.Status)))
	}
	if cursor, ok := in.After(); ok {
		query.Where(visit.IDGT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(in.Page, rows, func(v *ent.Visit) uuid.UUID { return v.ID })
	dtos, err := f.toVisitDTOs(ctx, rows)
	if err != nil {
		return nil, err
	}
	return rest.OK(visitsBody{dtos, next})
}

// openVisit checks that the account is one of the parties of the visit's patient.
func (f *Feature) openVisit(ctx context.Context, acc *ent.Account, id uuid.UUID, allowed ...care.Party) (care.Actor, *care.Case, error) {
	v, err := f.DB.Visit.Query().Where(visit.IDEQ(id)).WithPatient().WithEpisode().Only(ctx)
	if err != nil {
		return care.Actor{}, nil, err
	}
	cs := &care.Case{Patient: v.Edges.Patient, Episode: v.Edges.Episode}
	actor, err := f.Require(ctx, acc, cs.Patient, "visit", id, allowed...)
	return actor, cs, err
}

func (f *Feature) getVisit(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[visitBody], error) {
	v, err := f.DB.Visit.Query().Where(visit.IDEQ(in.ID)).WithPatient().Only(ctx)
	if err != nil {
		return nil, err
	}
	// Nobody is the main doctor before the first visit, and a covering doctor may open the record only during theirs. The
	// booking itself holds no medical information, so both see it.
	isTheirs := care.Or0(v.CoveringDoctorID) == acc.ID || v.EpisodeID == nil && v.DoctorID == acc.ID
	if isTheirs {
		if isTheirs, err = f.Holds(ctx, acc, rbac.VisitsManage); err != nil {
			return nil, err
		}
	}
	if !isTheirs {
		arranger := care.Party{Relation: care.Staff, Permission: rbac.AppointmentsCoversAssign}
		if _, err := f.Require(ctx, acc, v.Edges.Patient, "visit", in.ID, mainDoctor, reception, arranger); err != nil {
			return nil, err
		}
	}
	return f.visitAnswer(ctx, v)
}

type BookInput struct {
	Body struct {
		ClientKey   uuid.UUID  `json:"client_key"`
		PatientID   uuid.UUID  `json:"patient_id"`
		EpisodeID   *uuid.UUID `json:"episode_id,omitempty" doc:"Left out only for a first visit"`
		Kind        string     `json:"kind" enum:"first,follow_up,review"`
		ShiftID     *uuid.UUID `json:"shift_id,omitempty" doc:"With starts_at, to book a slot"`
		StartsAt    *time.Time `json:"starts_at,omitempty"`
		PlannedWeek string     `json:"planned_week,omitempty" format:"date" doc:"Any day of the week, instead of a slot"`
	}
}

func (f *Feature) bookVisit(ctx context.Context, acc *ent.Account, in *BookInput) (*rest.Body[visitBody], error) {
	patient, err := f.DB.Patient.Get(ctx, in.Body.PatientID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, patient, "patient", patient.ID, mainDoctor, reception)
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "visit.book", func(db *ent.Client) (uuid.UUID, error) {
		return f.storeVisit(ctx, db, actor, patient, in)
	})
	if err != nil {
		return nil, err
	}
	return f.showVisit(ctx, id)
}

func (f *Feature) storeVisit(ctx context.Context, db *ent.Client, actor care.Actor, patient *ent.Patient, in *BookInput) (uuid.UUID, error) {
	cs := &care.Case{Patient: patient}
	doctorID, err := f.doctorFor(ctx, db, cs, in)
	if err != nil {
		return uuid.Nil, err
	}
	create := db.Visit.Create().SetPatientID(patient.ID).SetNillableEpisodeID(in.Body.EpisodeID).
		SetKind(visit.Kind(in.Body.Kind)).SetCreatedBy(actor.Account.ID)
	if in.Body.Kind != "first" {
		days, err := settings.Number(ctx, db, "follow_up_tolerance_days")
		if err != nil {
			return uuid.Nil, err
		}
		create.SetToleranceDays(days)
	}

	hasSlot, hasWeek := in.Body.ShiftID != nil && in.Body.StartsAt != nil, in.Body.PlannedWeek != ""
	switch {
	case hasSlot && !hasWeek:
		slot, err := f.hold(ctx, db, NewTime{*in.Body.ShiftID, *in.Body.StartsAt})
		if err != nil {
			return uuid.Nil, err
		}
		if doctorID != 0 && slot.AccountID != doctorID {
			return uuid.Nil, errNotMainDoctorsShift()
		}
		if mayTreat, err := isDoctorFor(ctx, db, slot.AccountID, patient); err != nil {
			return uuid.Nil, err
		} else if !mayTreat {
			return uuid.Nil, rest.Invalid("shift_id", "Hãy chọn ca làm việc của bác sĩ.")
		}
		day := care.DateOf(slot.StartsAt)
		create.SetStatus(visit.StatusBooked).SetDoctorID(slot.AccountID).SetShiftID(slot.ShiftID).
			SetStartsAt(slot.StartsAt).SetEndsAt(slot.EndsAt).SetDueFrom(day).SetDueUntil(day)
	case hasWeek && in.Body.ShiftID == nil && in.Body.StartsAt == nil:
		if doctorID == 0 {
			return uuid.Nil, rest.Invalid("planned_week", "Lần khám đầu cần chọn khung giờ cụ thể.")
		}
		monday := care.MondayOf(care.ParseDay(in.Body.PlannedWeek))
		sunday := monday.AddDate(0, 0, 6)
		if sunday.Before(f.Today()) {
			return uuid.Nil, rest.Invalid("planned_week", "Tuần này đã qua.")
		}
		create.SetStatus(visit.StatusPlanned).SetDoctorID(doctorID).SetPlannedWeek(monday).SetDueFrom(monday).SetDueUntil(sunday)
	default:
		return uuid.Nil, rest.Invalid("starts_at", "Hãy gửi ca làm việc kèm giờ, hoặc chỉ gửi tuần dự kiến.")
	}
	v, err := create.Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}

	action := "visit.booked"
	if v.Status == visit.StatusPlanned {
		action = "visit.planned"
		if _, err := f.askWhenWeekHasShift(ctx, db, v); err != nil {
			return uuid.Nil, err
		}
	}
	if err := f.Log(ctx, db, actor, cs, action, "visit", v.ID); err != nil {
		return uuid.Nil, err
	}
	return v.ID, f.tellAboutVisit(ctx, db, actor, patient, v, "Lịch khám mới")
}

// isDoctorFor says whether this is a doctor who works here now. Nobody examines themselves.
func isDoctorFor(ctx context.Context, db *ent.Client, accountID int64, patient *ent.Patient) (bool, error) {
	if accountID == care.Or0(patient.AccountID) {
		return false, nil
	}
	return db.Doctor.Query().
		Where(doctor.AccountIDEQ(accountID), doctor.HasAccountWith(account.StatusEQ(account.StatusActive))).Exist(ctx)
}

func errNotMainDoctorsShift() error {
	return rest.Invalid("shift_id", "Hãy chọn ca làm việc của bác sĩ chính phụ trách người bệnh.")
}

// doctorFor returns the main doctor of the episode and fills in the case. A first visit has none yet, so it returns 0
// and whoever owns the slot sees the patient.
func (f *Feature) doctorFor(ctx context.Context, db *ent.Client, cs *care.Case, in *BookInput) (int64, error) {
	if in.Body.EpisodeID == nil {
		if in.Body.Kind != "first" {
			return 0, rest.Invalid("episode_id", "Lịch tái khám phải thuộc một đợt điều trị.")
		}
		return 0, nil
	}
	episode, err := db.TreatmentEpisode.Query().Where(treatmentepisode.IDEQ(*in.Body.EpisodeID)).ForUpdate().Only(ctx)
	if err != nil {
		return 0, err
	}
	if episode.PatientID != cs.Patient.ID {
		return 0, rest.Invalid("episode_id", "Đợt điều trị này thuộc về người bệnh khác.")
	}
	cs.Episode = episode
	if err := cs.RequireOpen(); err != nil {
		return 0, err
	}
	if err := cs.RequireNotClosing(ctx, db); err != nil {
		return 0, err
	}
	doctorID, err := care.MainDoctorID(ctx, db, episode.ID)
	if err == nil && doctorID == 0 {
		err = rest.Refuse("wrong_state", "Đợt điều trị này chưa có bác sĩ chính.")
	}
	return doctorID, err
}

// tellAboutVisit tells the doctors, those who had the visit before the change too, and the patient's side unless they
// did it themselves.
func (f *Feature) tellAboutVisit(
	ctx context.Context, db *ent.Client, actor care.Actor, patient *ent.Patient, v *ent.Visit, title string, earlier ...int64,
) error {
	news := care.Notice{Type: "visit.changed", Title: title, Body: "Lịch khám có thay đổi. Mở ứng dụng để xem."}
	if err := f.Tell(ctx, db, news, append(earlier, v.DoctorID, care.Or0(v.CoveringDoctorID))...); err != nil || actor.IsPatientSide() {
		return err
	}
	// Nobody is phoned about a week without a time. A cancelled one is different: the patient expects that call.
	if v.Status == visit.StatusPlanned {
		_, err := f.TellPatientSide(ctx, db, patient, care.ScheduleGroup, news)
		return err
	}
	isSoon := false
	if v.StartsAt != nil {
		var err error
		if isSoon, err = f.isSoon(ctx, db, *v.StartsAt); err != nil {
			return err
		}
	}
	return f.TellOrCall(ctx, db, patient, news, isSoon, calltask.KindTellChange, care.About{VisitID: v.ID})
}
