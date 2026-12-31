package shifts

import (
	"context"
	"slices"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicclosure"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
)

type span struct{ from, to time.Time }

func (s span) has(at time.Time) bool { return !at.Before(s.from) && at.Before(s.to) }

// daySpans is when the clinic is closed on each of these days.
func daySpans(from, to time.Time, half clinicclosure.Half) []span {
	var spans []span
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		off := span{care.StartOf(day), care.StartOf(day.AddDate(0, 0, 1))}
		switch half {
		case clinicclosure.HalfMorning:
			off.to = off.from.Add(12 * time.Hour)
		case clinicclosure.HalfAfternoon:
			off.from = off.from.Add(12 * time.Hour)
		}
		spans = append(spans, off)
	}
	return spans
}

// closeDays closes the shifts of those days or halves, and has the reception phone every patient booked then. It
// cancels no booking and looks for nobody to stand in. The caller holds the calendar, so no shift is added meanwhile.
func (f *Feature) closeDays(ctx context.Context, db *ent.Client, acc *ent.Account, off []span) (closuresAddedBody, error) {
	var out closuresAddedBody
	during := make([]predicate.Shift, len(off))
	for i, s := range off {
		during[i] = shift.And(shift.StartsAtLT(s.to), shift.EndsAtGT(s.from))
	}
	// shortcut: a shift over both halves closes whole when one is off, split it once the shifts page can add such shifts.
	open := db.Shift.Query().Where(shift.CancelledAtIsNil(), shift.EndsAtGT(f.Now()), shift.Or(during...)).
		Order(ent.Asc(shift.FieldID))
	closing, err := open.Clone().All(ctx)
	if err != nil {
		return out, err
	}
	// The same order of locks as closeShift: the bookings, then their shifts.
	before, err := f.bookingsOff(ctx, db, closing, off)
	if err != nil {
		return out, err
	}
	if err := before.lock(ctx, db); err != nil {
		return out, err
	}
	closing, err = open.ForUpdate(sql.WithLockClause("FOR NO KEY UPDATE")).All(ctx)
	if err != nil {
		return out, err
	}
	affected, err := f.bookingsOff(ctx, db, closing, off)
	if err != nil {
		return out, err
	}
	if !before.include(affected) {
		return out, errBookingsChanged
	}
	for _, s := range closing {
		if err := s.Update().SetCancelledAt(f.Now()).Exec(ctx); err != nil {
			return out, err
		}
		if err := audit.By(acc.ID, "shift.cancelled").On("shift", s.ID).Record(ctx, db); err != nil {
			return out, err
		}
	}
	if err := f.rebook(ctx, db, acc, affected); err != nil {
		return out, err
	}
	return closuresAddedBody{ClosedShifts: len(closing), ToRebook: len(affected.visits) + len(affected.sessions)}, nil
}

// bookingsOff is what nobody can attend to once these shifts close: whatever starts while the clinic is closed, and
// outside that, what loses the person who was going to do it.
func (f *Feature) bookingsOff(ctx context.Context, db *ent.Client, closing []*ent.Shift, off []span) (shiftBookings, error) {
	var rows shiftBookings
	ids := make([]uuid.UUID, len(closing))
	first, last := off[0].from, off[len(off)-1].to
	for i, s := range closing {
		ids[i] = s.ID
		if s.StartsAt.Before(first) {
			first = s.StartsAt
		}
		if s.EndsAt.After(last) {
			last = s.EndsAt
		}
	}
	visits, err := db.Visit.Query().Where(
		visit.StatusEQ(visit.StatusBooked), visit.StartsAtGT(f.Now()), visit.StartsAtGTE(first), visit.StartsAtLT(last),
	).All(ctx)
	if err != nil {
		return rows, err
	}
	sessions, err := db.TherapySession.Query().Where(
		therapysession.StatusEQ(therapysession.StatusBooked), therapysession.StartsAtGT(f.Now()),
		therapysession.StartsAtGTE(first), therapysession.StartsAtLT(last),
	).WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.Select(treatmentepisode.FieldPatientID) }).All(ctx)
	if err != nil {
		return rows, err
	}

	isLost := func(shiftID uuid.UUID, cover *int64, at time.Time) bool {
		if slices.ContainsFunc(off, func(s span) bool { return s.has(at) }) {
			return true
		}
		if cover == nil {
			return slices.Contains(ids, shiftID)
		}
		return slices.ContainsFunc(closing, func(s *ent.Shift) bool {
			return s.AccountID == *cover && span{s.StartsAt, s.EndsAt}.has(at)
		})
	}
	for _, v := range visits {
		if isLost(care.Or0(v.ShiftID), v.CoveringDoctorID, *v.StartsAt) {
			rows.visits = append(rows.visits, v)
		}
	}
	for _, s := range sessions {
		if isLost(s.ShiftID, s.CoveringTherapistID, s.StartsAt) {
			rows.sessions = append(rows.sessions, s)
		}
	}
	return rows, nil
}

func (rows shiftBookings) include(others shiftBookings) bool {
	locked := map[uuid.UUID]bool{}
	for _, v := range rows.visits {
		locked[v.ID] = true
	}
	for _, s := range rows.sessions {
		locked[s.ID] = true
	}
	return !slices.ContainsFunc(others.visits, func(v *ent.Visit) bool { return !locked[v.ID] }) &&
		!slices.ContainsFunc(others.sessions, func(s *ent.TherapySession) bool { return !locked[s.ID] })
}
