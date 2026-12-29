package bookings

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type BookSessionInput struct {
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		OrderID   uuid.UUID `json:"order_id"`
		NewTime
	}
}

// bookSession takes a slot of the therapist responsible for the order, up to the number of sessions ordered.
func (f *Feature) bookSession(ctx context.Context, acc *ent.Account, in *BookSessionInput) (*rest.Body[sessionBody], error) {
	order, err := f.DB.TherapyOrder.Get(ctx, in.Body.OrderID)
	if err != nil {
		return nil, err
	}
	cs, err := f.Case(ctx, f.DB, order.EpisodeID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "therapy_order", order.ID, reception)
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "therapy_session.book", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		if err := cs.RequireActive(); err != nil {
			return uuid.Nil, err
		}
		if err := cs.RequireNotClosing(ctx, db); err != nil {
			return uuid.Nil, err
		}
		order, err := db.TherapyOrder.Get(ctx, order.ID)
		if err != nil {
			return uuid.Nil, err
		}
		if order.Status != therapyorder.StatusAssigned {
			return uuid.Nil, rest.Refuse("wrong_state", "Chỉ định này chưa có kỹ thuật viên hoặc đã kết thúc.")
		}
		if order.SessionCount != nil {
			booked, err := db.TherapySession.Query().Where(therapysession.OrderIDEQ(order.ID),
				therapysession.StatusNotIn(therapysession.StatusCancelled, therapysession.StatusMissed, therapysession.StatusNotDone)).Count(ctx)
			if err != nil {
				return uuid.Nil, err
			}
			if booked >= *order.SessionCount {
				return uuid.Nil, rest.Refuse("all_booked", "Đã đặt hết các buổi tập bác sĩ chỉ định.")
			}
		}
		slot, err := f.hold(ctx, db, in.Body.NewTime)
		if err != nil {
			return uuid.Nil, err
		}
		responsible, err := care.OpenAssignment(ctx, db, order)
		if err != nil {
			return uuid.Nil, err
		}
		if responsible == nil || *responsible.TherapistID != slot.AccountID {
			return uuid.Nil, rest.Invalid("shift_id", "Hãy chọn ca làm việc của kỹ thuật viên phụ trách người bệnh.")
		}
		s, err := db.TherapySession.Create().SetEpisodeID(order.EpisodeID).SetOrderID(order.ID).SetTherapistID(slot.AccountID).
			SetIsAssessmentOnly(order.Kind == therapyorder.KindAssessment).SetShiftID(slot.ShiftID).
			SetStartsAt(slot.StartsAt).SetEndsAt(slot.EndsAt).SetCreatedBy(acc.ID).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.Log(ctx, db, actor, cs, "therapy_session.booked", "therapy_session", s.ID); err != nil {
			return uuid.Nil, err
		}
		return s.ID, f.tellAboutSession(ctx, db, actor, cs, s, "Buổi tập mới")
	})
	if err != nil {
		return nil, err
	}
	return f.showSession(ctx, id, cs)
}

// checkInSession is what opens the session to its therapist.
func (f *Feature) checkInSession(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[sessionBody], error) {
	return f.changeSession(ctx, acc, in.ID, func(db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession) error {
		if s.Status == therapysession.StatusCheckedIn {
			return nil
		}
		isTherapist := actor.Is(care.Therapist) || actor.Is(care.AssessingTherapist)
		if isTherapist && s.TherapistID != acc.ID {
			return rbac.ErrForbidden
		}
		if actor.Is(care.AssessingTherapist) && !s.IsAssessmentOnly {
			return rbac.ErrForbidden
		}
		if s.Status != therapysession.StatusBooked || !care.DateOf(s.StartsAt).Equal(f.Today()) {
			return rest.Refuse("wrong_state", "Chỉ buổi tập đã đặt cho hôm nay mới có thể bắt đầu.")
		}
		if err := s.Update().SetStatus(therapysession.StatusCheckedIn).Exec(ctx); err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "therapy_session.checked_in", "therapy_session", s.ID)
	},
		reception,
		care.Party{Relation: care.Therapist, Permission: rbac.TherapySessionsRecord},
		care.Party{Relation: care.AssessingTherapist, Permission: rbac.TherapySessionsRecord})
}
