package shifts

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

// Calendar is care.Shifts on the shifts table.
type Calendar struct{}

var _ care.Shifts = Calendar{}

type slotKey struct {
	shift uuid.UUID
	start int64
}

func keyOf(shiftID uuid.UUID, startsAt time.Time) slotKey {
	return slotKey{shiftID, startsAt.UnixMicro()}
}

// bookings counts what isn't cancelled in each slot of these shifts.
func bookings(ctx context.Context, db *ent.Client, rows []*ent.Shift) (map[slotKey]int, error) {
	taken := map[slotKey]int{}
	if len(rows) == 0 {
		return taken, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, s := range rows {
		ids[i] = s.ID
	}
	visits, err := db.Visit.Query().Where(visit.ShiftIDIn(ids...), visit.StatusNEQ(visit.StatusCancelled), visit.StartsAtNotNil()).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range visits {
		taken[keyOf(*v.ShiftID, *v.StartsAt)]++
	}
	sessions, err := db.TherapySession.Query().
		Where(therapysession.ShiftIDIn(ids...), therapysession.StatusNEQ(therapysession.StatusCancelled)).All(ctx)
	for _, s := range sessions {
		taken[keyOf(s.ShiftID, s.StartsAt)]++
	}
	return taken, err
}

// slots cuts a shift. What is left at the end and too short for a slot stays unused.
func slots(s *ent.Shift, taken map[slotKey]int) []care.Slot {
	length := time.Duration(s.SlotMinutes) * time.Minute
	var out []care.Slot
	for start := s.StartsAt; !start.Add(length).After(s.EndsAt); start = start.Add(length) {
		out = append(out, care.Slot{
			ShiftID: s.ID, AccountID: s.AccountID, StartsAt: start, EndsAt: start.Add(length),
			Places: s.Places - taken[keyOf(s.ID, start)],
		})
	}
	return out
}

// isInUse leaves out drafts, cancelled shifts, and those of whoever doesn't work here any more. Whatever chooses people
// or books patients must ask for it.
func isInUse() predicate.Shift {
	return shift.And(shift.ConfirmedAtNotNil(), shift.CancelledAtIsNil(), shift.HasAccountWith(care.WorksHere()))
}

// Hold serializes bookings without blocking the foreign key check when a move saves its old time.
func (Calendar) Hold(ctx context.Context, db *ent.Client, shiftID uuid.UUID, startsAt time.Time) (care.Slot, error) {
	s, err := db.Shift.Query().Where(shift.IDEQ(shiftID), isInUse()).
		ForUpdate(sql.WithLockClause("FOR NO KEY UPDATE")).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return care.Slot{}, err
	}
	if s == nil {
		return care.Slot{}, rest.Refuse("shift_not_confirmed", "Ca làm việc này chưa được chốt hoặc không còn hoạt động.")
	}
	isOut, err := care.OutOfService(ctx, db, s.AccountID, startsAt)
	if err != nil {
		return care.Slot{}, err
	}
	if isOut {
		return care.Slot{}, rest.Refuse("shift_not_confirmed", "Người này đang tạm ngừng nhận lịch.")
	}
	taken, err := bookings(ctx, db, []*ent.Shift{s})
	if err != nil {
		return care.Slot{}, err
	}
	for _, slot := range slots(s, taken) {
		if slot.StartsAt.Equal(startsAt) && slot.Places > 0 {
			return slot, nil
		}
	}
	return care.Slot{}, rest.Refuse("slot_full", "Khung giờ này đã kín chỗ.")
}

func workingAt(at time.Time) predicate.Shift {
	return shift.And(isInUse(), shift.StartsAtLTE(at), shift.EndsAtGT(at))
}

func (Calendar) IsWorking(ctx context.Context, db *ent.Client, accountID int64, at time.Time) (bool, error) {
	return db.Shift.Query().Where(shift.AccountIDEQ(accountID), workingAt(at)).Exist(ctx)
}

func (Calendar) HoldCover(ctx context.Context, db *ent.Client, accountID int64, at time.Time) (bool, error) {
	_, err := db.Shift.Query().Where(shift.AccountIDEQ(accountID), workingAt(at)).ForShare().FirstID(ctx)
	if ent.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

func (Calendar) HasShiftInWeek(ctx context.Context, db *ent.Client, accountID int64, monday time.Time) (bool, error) {
	return db.Shift.Query().Where(
		shift.AccountIDEQ(accountID), isInUse(),
		shift.StartsAtGTE(care.StartOf(monday)), shift.StartsAtLT(care.StartOf(monday.AddDate(0, 0, 7))),
	).Exist(ctx)
}

func (Calendar) NextFree(ctx context.Context, db *ent.Client, accountID int64, now time.Time, limit int) ([]care.Slot, error) {
	return free(ctx, db, now, limit, shift.AccountIDEQ(accountID))
}

// free returns the slots after now that still have a place, earliest shift first. A limit of 0 returns them all.
func free(ctx context.Context, db *ent.Client, now time.Time, limit int, which ...predicate.Shift) ([]care.Slot, error) {
	rows, err := db.Shift.Query().Where(isInUse(), shift.EndsAtGT(now)).Where(which...).
		Order(ent.Asc(shift.FieldStartsAt, shift.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	taken, err := bookings(ctx, db, rows)
	if err != nil {
		return nil, err
	}
	var out []care.Slot
	for _, s := range rows {
		isOut, err := care.OutOfService(ctx, db, s.AccountID, s.StartsAt)
		if err != nil {
			return nil, err
		}
		if isOut {
			continue
		}
		for _, slot := range slots(s, taken) {
			if limit > 0 && len(out) == limit {
				return out, nil
			}
			if slot.Places > 0 && slot.StartsAt.After(now) {
				out = append(out, slot)
			}
		}
	}
	return out, nil
}

type FreeSlotsInput struct {
	Date    string `query:"date" required:"true" format:"date"`
	StaffID int64  `query:"staff_id" doc:"Left out for every doctor"`
}

type FreeSlotDTO struct {
	Staff    care.AccountRef `json:"staff"`
	ShiftID  uuid.UUID       `json:"shift_id"`
	StartsAt time.Time       `json:"starts_at"`
	EndsAt   time.Time       `json:"ends_at"`
}

type freeSlotsBody struct {
	Slots []FreeSlotDTO `json:"slots"`
}

// freeSlots is for whoever books visits: the slots of one person, or of every doctor for a first visit.
func (f *Feature) freeSlots(ctx context.Context, acc *ent.Account, in *FreeSlotsInput) (*rest.Body[freeSlotsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AppointmentsManage, rbac.VisitsManage); err != nil {
		return nil, err
	}
	day := care.ParseDay(in.Date)
	which := []predicate.Shift{
		shift.StartsAtGTE(care.StartOf(day)), shift.StartsAtLT(care.StartOf(day.AddDate(0, 0, 1))),
	}
	if in.StaffID != 0 {
		which = append(which, shift.AccountIDEQ(in.StaffID))
	} else {
		which = append(which, func(s *sql.Selector) {
			doctors := sql.Table(doctor.Table)
			s.Where(sql.In(s.C(shift.FieldAccountID), sql.Select(doctors.C(doctor.FieldAccountID)).From(doctors)))
		})
	}
	found, err := free(ctx, f.DB, f.Now(), 0, which...)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, slot := range found {
		ids = append(ids, slot.AccountID)
	}
	people, err := care.LoadPeople(ctx, f.DB, ids, nil)
	if err != nil {
		return nil, err
	}
	out := make([]FreeSlotDTO, len(found))
	for i, slot := range found {
		out[i] = FreeSlotDTO{people.Account(slot.AccountID), slot.ShiftID, slot.StartsAt, slot.EndsAt}
	}
	return rest.OK(freeSlotsBody{out})
}
