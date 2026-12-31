package shifts

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/availability"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

func (f *Feature) registerOwn(grp *huma.Group) {
	const tag = "Shifts"
	rest.Add(grp, tag, "own-shifts-list", http.MethodGet, "/me/shifts", "List the caller's own shifts and free time", 200, f.listOwn)
	rest.Add(grp, tag, "own-shifts-no-conflict", http.MethodPut, "/me/shifts/{id}/no-conflict",
		"Say that a shift doesn't clash with work elsewhere", 204, f.confirmNoConflict)
	rest.Add(grp, tag, "availabilities-add", http.MethodPost, "/me/availabilities", "Offer free time to the clinic", 201, f.addAvailability)
	rest.Add(grp, tag, "availabilities-remove", http.MethodDelete, "/me/availabilities/{id}", "Take back free time", 204, f.removeAvailability)
}

type FreeTimeDTO struct {
	ID       uuid.UUID `json:"id"`
	StaffID  int64     `json:"staff_id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

func toFreeTimeDTO(a *ent.Availability) FreeTimeDTO {
	return FreeTimeDTO{a.ID, a.AccountID, a.StartsAt, a.EndsAt}
}

// availabilities are those of these people, or of everybody.
func (f *Feature) availabilities(ctx context.Context, from, until time.Time, staffIDs ...int64) ([]FreeTimeDTO, error) {
	query := f.DB.Availability.Query().Where(availability.StartsAtGTE(from), availability.StartsAtLT(until))
	if len(staffIDs) > 0 {
		query.Where(availability.AccountIDIn(staffIDs...))
	}
	rows, err := query.Order(ent.Asc(availability.FieldStartsAt, availability.FieldID)).All(ctx)
	out := make([]FreeTimeDTO, len(rows))
	for i, row := range rows {
		out[i] = toFreeTimeDTO(row)
	}
	return out, err
}

func freeTime(ctx context.Context, db *ent.Client, accountID int64, from, to time.Time) ([]span, error) {
	rows, err := db.Availability.Query().Where(
		availability.AccountIDEQ(accountID), availability.StartsAtLT(to), availability.EndsAtGT(from)).All(ctx)
	out := make([]span, len(rows))
	for i, row := range rows {
		out[i] = span{row.StartsAt, row.EndsAt}
	}
	return out, err
}

// collaborates refuses whoever isn't a doctor or therapist here, and says whether the caller is a collaborator.
func (f *Feature) collaborates(ctx context.Context, acc *ent.Account) (bool, error) {
	practises, err := care.Practises(ctx, f.DB, acc.ID)
	if err != nil {
		return false, err
	}
	if !practises {
		return false, rbac.ErrForbidden
	}
	practices, err := care.PracticesInForce(ctx, f.DB, acc.ID)
	return isCollaborator(practices[acc.ID]), err
}

func (f *Feature) requireCollaborator(ctx context.Context, acc *ent.Account) error {
	is, err := f.collaborates(ctx, acc)
	if err == nil && !is {
		err = rest.Refuse("not_a_collaborator", "Chỉ người đăng ký làm cộng tác mới gửi giờ rảnh và xác nhận ca.")
	}
	return err
}

type ownShiftsBody struct {
	IsCollaborator bool          `json:"is_collaborator"`
	Shifts         []ShiftDTO    `json:"shifts" doc:"Earliest first. Drafts only for a collaborator, who has to confirm them"`
	Availabilities []FreeTimeDTO `json:"availabilities"`
}

func (f *Feature) listOwn(ctx context.Context, acc *ent.Account, in *ListInput) (*rest.Body[ownShiftsBody], error) {
	collaborates, err := f.collaborates(ctx, acc)
	if err != nil {
		return nil, err
	}
	from, until := in.span()
	query := f.DB.Shift.Query().Where(
		shift.AccountIDEQ(acc.ID), shift.CancelledAtIsNil(), shift.StartsAtGTE(from), shift.StartsAtLT(until))
	if !collaborates {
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
	out := ownShiftsBody{IsCollaborator: collaborates, Shifts: make([]ShiftDTO, len(rows))}
	for i, s := range rows {
		out.Shifts[i] = toDTO(s, taken)
	}
	if out.Availabilities, err = f.availabilities(ctx, from, until, acc.ID); err != nil {
		return nil, err
	}
	return rest.OK(out)
}

func (f *Feature) confirmNoConflict(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	if err := f.requireCollaborator(ctx, acc); err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		s, err := db.Shift.Query().Where(shift.IDEQ(in.ID), shift.AccountIDEQ(acc.ID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		if s.CancelledAt != nil || !s.EndsAt.After(f.Now()) {
			return rest.Refuse("wrong_state", "Ca làm việc này đã qua hoặc đã bị hủy.")
		}
		if s.NoConflictAt != nil {
			return nil
		}
		if err := s.Update().SetNoConflictAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "shift.no_conflict").On("shift", s.ID).Record(ctx, db)
	})
}

type AddAvailabilityInput struct {
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		StartsAt  time.Time `json:"starts_at"`
		EndsAt    time.Time `json:"ends_at" doc:"On the same day"`
	}
}

type freeTimeBody struct {
	Availability FreeTimeDTO `json:"availability"`
}

func (f *Feature) addAvailability(ctx context.Context, acc *ent.Account, in *AddAvailabilityInput) (*rest.Body[freeTimeBody], error) {
	if err := f.requireCollaborator(ctx, acc); err != nil {
		return nil, err
	}
	from, to := in.Body.StartsAt, in.Body.EndsAt
	if !to.After(f.Now()) {
		return nil, rest.Invalid("ends_at", "Giờ rảnh này đã qua.")
	}
	if !to.After(from) || !care.DateOf(from).Equal(care.DateOf(to)) {
		return nil, rest.Invalid("ends_at", "Giờ kết thúc phải sau giờ bắt đầu và trong cùng ngày.")
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "availability.add", func(db *ent.Client) (uuid.UUID, error) {
		if err := lockPerson(ctx, db, acc.ID); err != nil {
			return uuid.Nil, err
		}
		taken, err := freeTime(ctx, db, acc.ID, from, to)
		if err != nil {
			return uuid.Nil, err
		}
		if len(taken) > 0 {
			return uuid.Nil, rest.Invalid("starts_at", "Bạn đã gửi giờ rảnh trùng khoảng này.")
		}
		row, err := db.Availability.Create().SetAccountID(acc.ID).SetStartsAt(from).SetEndsAt(to).SetCreatedAt(f.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		return row.ID, audit.By(acc.ID, "availability.added").On("availability", row.ID).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	row, err := f.DB.Availability.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return rest.OK(freeTimeBody{toFreeTimeDTO(row)})
}

// removeAvailability keeps what a shift still needs: the manager has to cancel that first.
func (f *Feature) removeAvailability(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	if _, err := f.collaborates(ctx, acc); err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		// Whoever plans a shift for this person locks the same row.
		if err := lockPerson(ctx, db, acc.ID); err != nil {
			return err
		}
		row, err := db.Availability.Query().Where(availability.IDEQ(in.ID), availability.AccountIDEQ(acc.ID)).Only(ctx)
		if err != nil {
			return err
		}
		isPlanned, err := db.Shift.Query().Where(
			shift.AccountIDEQ(acc.ID), shift.CancelledAtIsNil(), shift.EndsAtGT(f.Now()),
			shift.StartsAtLT(row.EndsAt), shift.EndsAtGT(row.StartsAt),
		).Exist(ctx)
		if err != nil {
			return err
		}
		if isPlanned {
			return rest.Refuse("availability_used", "Đã có ca xếp trong giờ rảnh này. Hãy nhờ Trưởng khoa bỏ ca trước.")
		}
		if err := db.Availability.DeleteOne(row).Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "availability.removed").On("availability", row.ID).Record(ctx, db)
	})
}
