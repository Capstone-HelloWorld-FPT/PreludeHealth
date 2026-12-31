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
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Shifts"
	rest.Add(grp, tag, "shifts-list", http.MethodGet, "/shifts", "List shifts between two days, and who can have one", 200, f.list)
	rest.Add(grp, tag, "shifts-add", http.MethodPost, "/shifts", "Add a draft of a shift", 201, f.add)
	rest.Add(grp, tag, "shifts-change", http.MethodPut, "/shifts/{id}", "Change when a shift starts and ends", 200, f.change)
	rest.Add(grp, tag, "shifts-confirm", http.MethodPut, "/shifts/confirmations", "Confirm drafts, so that they can be booked", 200, f.confirm)
	rest.Add(grp, tag, "shifts-cancel", http.MethodDelete, "/shifts/{id}", "Cancel a shift nobody has booked", 204, f.cancel)
	f.registerOwn(grp)
	f.registerCalendar(grp)
	rest.Add(grp, tag, "free-slots-list", http.MethodGet, "/free-slots", "List the free slots of a day", 200, f.freeSlots)
}

type ShiftDTO struct {
	ID            uuid.UUID `json:"id"`
	StaffID       int64     `json:"staff_id"`
	StartsAt      time.Time `json:"starts_at"`
	EndsAt        time.Time `json:"ends_at"`
	Booked        int       `json:"booked" doc:"How many bookings it has"`
	IsConfirmed   bool      `json:"is_confirmed" doc:"A draft is never used to choose somebody or to book"`
	HasNoConflict bool      `json:"has_no_conflict" doc:"Whether a collaborator said that they don't work elsewhere then"`
}

type StaffDTO struct {
	care.AccountRef
	IsDoctor       bool                   `json:"is_doctor"`
	Skills         []string               `json:"skills" doc:"What they treat as a therapist: physical, occupational or speech"`
	IsRegistered   bool                   `json:"is_registered" doc:"Whether their practising registration lets them have a new shift today"`
	IsCollaborator bool                   `json:"is_collaborator" doc:"Their shifts need their free time and their own confirmation"`
	Hours          []schema.PracticeHours `json:"hours" doc:"When they are registered to practise at the clinic"`
}

type ListInput struct {
	From string `query:"from" required:"true" format:"date"`
	To   string `query:"to" required:"true" format:"date"`
}

func (in *ListInput) span() (from, until time.Time) {
	return care.StartOf(care.ParseDay(in.From)), care.StartOf(care.ParseDay(in.To).AddDate(0, 0, 1))
}

type shiftsBody struct {
	Shifts         []ShiftDTO    `json:"shifts" doc:"Earliest first. Only the manager of shifts gets the drafts"`
	Staff          []StaffDTO    `json:"staff" doc:"Every doctor and therapist, doctors first"`
	Availabilities []FreeTimeDTO `json:"availabilities" doc:"When collaborators can work. Only the manager of shifts gets them"`
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, in *ListInput) (*rest.Body[shiftsBody], error) {
	err := f.RequirePermission(ctx, acc, rbac.ClinicShiftsManage, rbac.AppointmentsManage, rbac.AppointmentsCoversAssign)
	if err != nil {
		return nil, err
	}
	isManager, err := f.Holds(ctx, acc, rbac.ClinicShiftsManage)
	if err != nil {
		return nil, err
	}
	from, until := in.span()
	query := f.DB.Shift.Query().Where(shift.CancelledAtIsNil(), shift.StartsAtGTE(from), shift.StartsAtLT(until))
	if !isManager {
		query.Where(shift.ConfirmedAtNotNil())
	}
	rows, err := query.Order(ent.Asc(shift.FieldStartsAt, shift.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	taken, err := bookings(ctx, f.DB, rows)
	if err != nil {
		return nil, err
	}
	out := shiftsBody{Shifts: make([]ShiftDTO, len(rows)), Availabilities: []FreeTimeDTO{}}
	for i, s := range rows {
		out.Shifts[i] = toDTO(s, taken)
	}
	if out.Staff, err = f.staff(ctx); err != nil {
		return nil, err
	}
	if isManager {
		if out.Availabilities, err = f.availabilities(ctx, from, until); err != nil {
			return nil, err
		}
	}
	return rest.OK(out)
}

func toDTO(s *ent.Shift, taken map[slotKey]int) ShiftDTO {
	dto := ShiftDTO{
		ID: s.ID, StaffID: s.AccountID, StartsAt: s.StartsAt, EndsAt: s.EndsAt,
		IsConfirmed: s.ConfirmedAt != nil, HasNoConflict: s.NoConflictAt != nil,
	}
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
	ids := make([]int64, len(out))
	for i, who := range out {
		ids[i] = who.ID
	}
	practices, err := care.PracticesInForce(ctx, f.DB, ids...)
	if err != nil {
		return nil, err
	}
	for i := range out {
		practice := practices[out[i].ID]
		out[i].IsRegistered = slices.Contains(registered, out[i].ID)
		out[i].IsCollaborator, out[i].Hours = isCollaborator(practice), clinicHours(practice)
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
	return f.show(ctx, id)
}

func (f *Feature) show(ctx context.Context, id uuid.UUID) (*rest.Body[shiftBody], error) {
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
	fit, err := f.fit(ctx, db, in.Body.StaffID, from, to, uuid.Nil)
	if err != nil {
		return uuid.Nil, err
	}
	s, err := db.Shift.Create().SetAccountID(in.Body.StaffID).SetStartsAt(from).SetEndsAt(to).SetSlotMinutes(fit.minutes).
		SetPlaces(fit.places).SetCreatedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if fit.isCollaborator {
		if err := f.askCollaborator(ctx, db, s.AccountID); err != nil {
			return uuid.Nil, err
		}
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
