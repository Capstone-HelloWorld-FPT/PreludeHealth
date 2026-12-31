package shifts

import (
	"context"
	"errors"
	"net/http"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ChangeShiftInput struct {
	rest.ID
	Body struct {
		StartsAt time.Time `json:"starts_at"`
		EndsAt   time.Time `json:"ends_at" doc:"On the same day"`
	}
}

// change never moves or cancels a booking: it refuses when one would fall outside the shift. A collaborator has to
// confirm again unless the new hours are within the old ones, and until then the shift is a draft.
func (f *Feature) change(ctx context.Context, acc *ent.Account, in *ChangeShiftInput) (*rest.Body[shiftBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicShiftsManage); err != nil {
		return nil, err
	}
	from, to := in.Body.StartsAt, in.Body.EndsAt
	err := f.InTx(ctx, func(db *ent.Client) error {
		s, err := db.Shift.Get(ctx, in.ID.ID)
		if err != nil {
			return err
		}
		if s.CancelledAt == nil && s.StartsAt.Equal(from) && s.EndsAt.Equal(to) {
			return nil
		}
		if s.CancelledAt != nil || !s.EndsAt.After(f.Now()) {
			return rest.Refuse("wrong_state", "Ca làm việc này đã qua hoặc đã bị hủy.")
		}
		fit, err := f.fit(ctx, db, s.AccountID, from, to, s.ID)
		if err != nil {
			return err
		}
		// Booking a slot and cancelling lock the same row.
		if s, err = db.Shift.Query().Where(shift.IDEQ(s.ID), shift.CancelledAtIsNil()).
			ForUpdate(sql.WithLockClause("FOR NO KEY UPDATE")).Only(ctx); err != nil {
			return err
		}
		asksAgain := fit.isCollaborator && (from.Before(s.StartsAt) || to.After(s.EndsAt))
		taken, err := bookings(ctx, db, []*ent.Shift{s})
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			moved := *s
			moved.StartsAt, moved.EndsAt = from, to
			kept := 0
			for _, slot := range slots(&moved, nil) {
				if taken[keyOf(s.ID, slot.StartsAt)] > 0 {
					kept++
				}
			}
			if asksAgain || kept < len(taken) {
				return rest.Refuse("shift_booked", "Ca làm việc này đã có lịch hẹn. Hãy dời hoặc hủy các lịch đó trước.")
			}
			fit.minutes, fit.places = s.SlotMinutes, s.Places
		}
		covers, err := readShiftBookings(ctx, db, s)
		if err != nil {
			return err
		}
		if covers.standsIn(s.AccountID, func(at time.Time) bool { return asksAgain || !(span{from, to}).has(at) }) {
			return rest.Refuse("shift_booked", "Nhân viên này đang làm thay một lịch hẹn trong ca. Hãy đổi người thay trước.")
		}
		update := s.Update().SetStartsAt(from).SetEndsAt(to).SetSlotMinutes(fit.minutes).SetPlaces(fit.places)
		if asksAgain {
			update.ClearNoConflictAt().ClearConfirmedAt()
			if err := f.askCollaborator(ctx, db, s.AccountID); err != nil {
				return err
			}
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "shift.changed").On("shift", s.ID).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, in.ID.ID)
}

type ConfirmShiftsInput struct {
	Body struct {
		ShiftIDs []uuid.UUID `json:"shift_ids" minItems:"1" maxItems:"200"`
	}
}

type RefusedShiftDTO struct {
	ShiftID uuid.UUID `json:"shift_id"`
	Message string    `json:"message"`
}

type confirmedShiftsBody struct {
	Confirmed []uuid.UUID       `json:"confirmed"`
	Refused   []RefusedShiftDTO `json:"refused" doc:"These stay drafts"`
}

// confirm takes each shift by itself, so one that can't be confirmed doesn't hold up the rest of the week.
func (f *Feature) confirm(ctx context.Context, acc *ent.Account, in *ConfirmShiftsInput) (*rest.Body[confirmedShiftsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicShiftsManage); err != nil {
		return nil, err
	}
	out := confirmedShiftsBody{Confirmed: []uuid.UUID{}, Refused: []RefusedShiftDTO{}}
	for _, id := range in.Body.ShiftIDs {
		err := f.InTx(ctx, func(db *ent.Client) error { return f.confirmOne(ctx, db, acc, id) })
		if err == nil {
			out.Confirmed = append(out.Confirmed, id)
			continue
		}
		message := whyNot(err)
		if message == "" {
			return nil, err
		}
		out.Refused = append(out.Refused, RefusedShiftDTO{id, message})
	}
	return rest.OK(out)
}

// whyNot is what to tell the manager, or nothing when it isn't a refusal.
func whyNot(err error) string {
	var refusal *rest.Refusal
	if errors.As(err, &refusal) {
		return refusal.Detail
	}
	var invalid *huma.ErrorModel
	if errors.As(err, &invalid) && invalid.Status == http.StatusUnprocessableEntity && len(invalid.Errors) > 0 {
		return invalid.Errors[0].Message
	}
	return ""
}

func (f *Feature) confirmOne(ctx context.Context, db *ent.Client, acc *ent.Account, id uuid.UUID) error {
	draft, err := db.Shift.Get(ctx, id)
	if err != nil {
		return err
	}
	if draft.ConfirmedAt != nil && draft.CancelledAt == nil {
		return nil
	}
	// The calendar, the registration or the free time may have changed since it was drafted.
	fit, err := f.fit(ctx, db, draft.AccountID, draft.StartsAt, draft.EndsAt, id)
	if err != nil {
		return err
	}
	s, err := db.Shift.Query().Where(shift.IDEQ(id)).ForUpdate(sql.WithLockClause("FOR NO KEY UPDATE")).Only(ctx)
	if err != nil {
		return err
	}
	switch {
	case s.CancelledAt != nil || !s.StartsAt.Equal(draft.StartsAt) || !s.EndsAt.Equal(draft.EndsAt):
		return rest.Refuse("wrong_state", "Ca làm việc này vừa bị hủy hoặc đổi giờ.")
	case s.ConfirmedAt != nil:
		return nil
	case fit.isCollaborator && s.NoConflictAt == nil:
		return rest.Refuse("conflict_not_confirmed", "Người cộng tác chưa xác nhận ca này không trùng giờ ở nơi khác.")
	}
	if err := s.Update().SetConfirmedAt(f.Now()).SetSlotMinutes(fit.minutes).SetPlaces(fit.places).Exec(ctx); err != nil {
		return err
	}
	return audit.By(acc.ID, "shift.confirmed").On("shift", s.ID).Record(ctx, db)
}
