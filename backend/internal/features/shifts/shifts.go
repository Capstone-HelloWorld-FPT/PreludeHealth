// Package shifts is when the clinic is open, when doctors and therapists work, and the slots that patients book in it.
package shifts

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Shifts"
	rest.Add(grp, tag, "shifts-list", http.MethodGet, "/shifts", "List shifts between two days, and who can have one", 200, f.list)
	rest.Add(grp, tag, "shifts-add", http.MethodPost, "/shifts", "Add a shift", 201, f.add)
	rest.Add(grp, tag, "shifts-cancel", http.MethodDelete, "/shifts/{id}", "Cancel a shift nobody has booked", 204, f.cancel)
	f.registerCalendar(grp)
	rest.Add(grp, tag, "free-slots-list", http.MethodGet, "/free-slots", "List the free slots of a day", 200, f.freeSlots)
}

type ShiftDTO struct {
	ID       uuid.UUID `json:"id"`
	StaffID  int64     `json:"staff_id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Booked   int       `json:"booked" doc:"How many bookings it has"`
}

type StaffDTO struct {
	care.AccountRef
	IsDoctor     bool     `json:"is_doctor"`
	Skills       []string `json:"skills" doc:"What they treat as a therapist: physical, occupational or speech"`
	IsRegistered bool     `json:"is_registered" doc:"Whether their practising registration lets them have a new shift today"`
}

type ListInput struct {
	From string `query:"from" required:"true" format:"date"`
	To   string `query:"to" required:"true" format:"date"`
}

type shiftsBody struct {
	Shifts []ShiftDTO `json:"shifts" doc:"Earliest first"`
	Staff  []StaffDTO `json:"staff" doc:"Every doctor and therapist, doctors first"`
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, in *ListInput) (*rest.Body[shiftsBody], error) {
	err := f.RequirePermission(ctx, acc, rbac.ClinicShiftsManage, rbac.AppointmentsManage, rbac.AppointmentsCoversAssign)
	if err != nil {
		return nil, err
	}
	rows, err := f.DB.Shift.Query().Where(
		shift.CancelledAtIsNil(), shift.StartsAtGTE(care.StartOf(care.ParseDay(in.From))),
		shift.StartsAtLT(care.StartOf(care.ParseDay(in.To).AddDate(0, 0, 1))),
	).Order(ent.Asc(shift.FieldStartsAt, shift.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	taken, err := bookings(ctx, f.DB, rows)
	if err != nil {
		return nil, err
	}
	out := shiftsBody{Shifts: make([]ShiftDTO, len(rows))}
	for i, s := range rows {
		out.Shifts[i] = toDTO(s, taken)
	}
	out.Staff, err = f.staff(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(out)
}

func toDTO(s *ent.Shift, taken map[slotKey]int) ShiftDTO {
	dto := ShiftDTO{ID: s.ID, StaffID: s.AccountID, StartsAt: s.StartsAt, EndsAt: s.EndsAt}
	for key, count := range taken {
		if key.shift == s.ID {
			dto.Booked += count
		}
	}
	return dto
}

func (f *Feature) staff(ctx context.Context) ([]StaffDTO, error) {
	isActive := care.WorksHere()
	doctors, err := f.DB.Doctor.Query().Where(doctor.HasAccountWith(isActive)).
		Order(ent.Asc(doctor.FieldAccountID)).WithAccount().All(ctx)
	if err != nil {
		return nil, err
	}
	skills, err := f.DB.TherapistSkill.Query().Where(therapistskill.HasTherapistWith(isActive)).
		Order(ent.Asc(therapistskill.FieldTherapistID, therapistskill.FieldSkill)).WithTherapist().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StaffDTO, 0, len(doctors)+len(skills))
	for _, d := range doctors {
		out = append(out, StaffDTO{AccountRef: care.ToAccountRef(d.Edges.Account), IsDoctor: true, Skills: []string{}})
	}
	for _, s := range skills {
		i := slices.IndexFunc(out, func(who StaffDTO) bool { return who.ID == s.TherapistID })
		if i < 0 {
			i = len(out)
			out = append(out, StaffDTO{AccountRef: care.ToAccountRef(s.Edges.Therapist)})
		}
		out[i].Skills = append(out[i].Skills, string(s.Skill))
	}
	registered, err := f.DB.Account.Query().Where(isActive, care.RegisteredOn(f.Today())).IDs(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].IsRegistered = slices.Contains(registered, out[i].ID)
	}
	return out, nil
}

type AddInput struct {
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		StaffID   int64     `json:"staff_id"`
		StartsAt  time.Time `json:"starts_at"`
		EndsAt    time.Time `json:"ends_at" doc:"On the same day"`
	}
}

type shiftBody struct {
	Shift ShiftDTO `json:"shift"`
}

func (f *Feature) add(ctx context.Context, acc *ent.Account, in *AddInput) (*rest.Body[shiftBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicShiftsManage); err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "shift.add", func(db *ent.Client) (uuid.UUID, error) {
		return f.store(ctx, db, acc, in)
	})
	if err != nil {
		return nil, err
	}
	s, err := f.DB.Shift.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	taken, err := bookings(ctx, f.DB, []*ent.Shift{s})
	if err != nil {
		return nil, err
	}
	return rest.OK(shiftBody{toDTO(s, taken)})
}

func (f *Feature) store(ctx context.Context, db *ent.Client, acc *ent.Account, in *AddInput) (uuid.UUID, error) {
	from, to := in.Body.StartsAt, in.Body.EndsAt
	if !to.After(f.Now()) {
		return uuid.Nil, rest.Invalid("ends_at", "Ca làm việc này đã qua.")
	}
	minutes, err := settings.Number(ctx, db, "slot_minutes")
	if err != nil {
		return uuid.Nil, err
	}
	places, err := settings.Number(ctx, db, "slot_capacity")
	if err != nil {
		return uuid.Nil, err
	}
	if to.Before(from.Add(time.Duration(minutes)*time.Minute)) || !care.DateOf(from).Equal(care.DateOf(to)) {
		return uuid.Nil, rest.Invalid("ends_at", "Ca làm việc phải dài ít nhất một khung giờ và kết thúc trong cùng ngày.")
	}

	if err := requireOpen(ctx, db, from, to); err != nil {
		return uuid.Nil, err
	}

	// Two shifts of one person at the same moment wait for each other here.
	person, err := db.Account.Query().Where(account.IDEQ(in.Body.StaffID), care.WorksHere()).ForUpdate().Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return uuid.Nil, err
	}
	isStaff := false
	if person != nil {
		if isStaff, err = db.Doctor.Query().Where(doctor.AccountIDEQ(person.ID)).Exist(ctx); err == nil && !isStaff {
			isStaff, err = db.TherapistSkill.Query().Where(therapistskill.TherapistIDEQ(person.ID)).Exist(ctx)
		}
		if err != nil {
			return uuid.Nil, err
		}
	}
	if !isStaff {
		return uuid.Nil, rest.Invalid("staff_id", "Hãy chọn bác sĩ hoặc kỹ thuật viên của phòng khám.")
	}
	if err := care.RequireRegistration(ctx, db, person.ID, care.DateOf(from)); err != nil {
		return uuid.Nil, err
	}
	overlaps, err := db.Shift.Query().Where(
		shift.AccountIDEQ(person.ID), shift.CancelledAtIsNil(), shift.StartsAtLT(to), shift.EndsAtGT(from),
	).Exist(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if overlaps {
		return uuid.Nil, rest.Refuse("shift_overlaps", "Nhân viên này đã có ca làm việc trùng khung giờ đó.")
	}
	s, err := db.Shift.Create().SetAccountID(person.ID).SetStartsAt(from).SetEndsAt(to).SetSlotMinutes(minutes).
		SetPlaces(places).SetCreatedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	return s.ID, audit.By(acc.ID, "shift.added").On("shift", s.ID).Record(ctx, db)
}

func (f *Feature) cancel(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicShiftsManage); err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		// Booking a slot locks the same row, so nobody books it while it is cancelled.
		s, err := db.Shift.Query().Where(shift.IDEQ(in.ID)).ForUpdate().Only(ctx)
		if err != nil || s.CancelledAt != nil {
			return err
		}
		if !s.EndsAt.After(f.Now()) {
			return rest.Refuse("wrong_state", "Ca làm việc này đã qua.")
		}
		taken, err := bookings(ctx, db, []*ent.Shift{s})
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			return rest.Refuse("shift_booked", "Ca làm việc này đã có lịch hẹn. Hãy dời hoặc hủy các lịch đó trước.")
		}
		if err := s.Update().SetCancelledAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "shift.cancelled").On("shift", s.ID).Record(ctx, db)
	})
}
