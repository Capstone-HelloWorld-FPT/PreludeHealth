package shifts

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type AffectedBooking struct {
	Kind           string            `json:"kind" enum:"visit,therapy_session"`
	ID             uuid.UUID         `json:"id"`
	Patient        care.PatientRef   `json:"patient"`
	StartsAt       time.Time         `json:"starts_at"`
	EndsAt         time.Time         `json:"ends_at"`
	PossibleCovers []care.AccountRef `json:"possible_covers"`
}

type affectedBookingsBody struct {
	Bookings []AffectedBooking `json:"bookings" doc:"Earliest first"`
}

func (f *Feature) listAffectedBookings(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[affectedBookingsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AppointmentsManage, rbac.AppointmentsCoversAssign); err != nil {
		return nil, err
	}
	s, err := f.DB.Shift.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	now := f.Now()
	visits, err := shiftVisits(f.DB, s).Where(
		visit.StatusEQ(visit.StatusBooked), visit.EndsAtGT(now), visit.HasPatientWith(care.NotOwn(acc.ID)),
		visit.Or(visit.CoveringDoctorIDIsNil(), visit.CoveringDoctorIDEQ(s.AccountID)),
	).WithPatient().All(ctx)
	if err != nil {
		return nil, err
	}
	sessions, err := shiftSessions(f.DB, s).Where(
		therapysession.StatusEQ(therapysession.StatusBooked), therapysession.EndsAtGT(now),
		therapysession.HasEpisodeWith(treatmentepisode.HasPatientWith(care.NotOwn(acc.ID))),
		therapysession.Or(therapysession.CoveringTherapistIDIsNil(), therapysession.CoveringTherapistIDEQ(s.AccountID)),
	).WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() }).WithOrder().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AffectedBooking, 0, len(visits)+len(sessions))
	for _, v := range visits {
		p := v.Edges.Patient
		covers, err := f.possibleCovers(ctx, *v.StartsAt, "", s.AccountID, v.DoctorID, care.Or0(p.AccountID))
		if err != nil {
			return nil, err
		}
		out = append(out, AffectedBooking{"visit", v.ID, care.ToPatientRef(p), *v.StartsAt, *v.EndsAt, covers})
	}
	for _, session := range sessions {
		p := session.Edges.Episode.Edges.Patient
		covers, err := f.possibleCovers(ctx, session.StartsAt, therapistskill.Skill(session.Edges.Order.Skill),
			s.AccountID, session.TherapistID, care.Or0(p.AccountID))
		if err != nil {
			return nil, err
		}
		out = append(out, AffectedBooking{"therapy_session", session.ID, care.ToPatientRef(p), session.StartsAt, session.EndsAt, covers})
	}
	slices.SortFunc(out, func(a, b AffectedBooking) int {
		if order := a.StartsAt.Compare(b.StartsAt); order != 0 {
			return order
		}
		return cmp.Compare(a.ID.String(), b.ID.String())
	})
	if err := f.LogListView(ctx, acc, "shift_affected_bookings"); err != nil {
		return nil, err
	}
	return rest.OK(affectedBookingsBody{out})
}

func shiftVisits(db *ent.Client, s *ent.Shift) *ent.VisitQuery {
	return db.Visit.Query().Where(visit.Or(visit.ShiftIDEQ(s.ID), visit.And(
		visit.CoveringDoctorIDEQ(s.AccountID), visit.StartsAtGTE(s.StartsAt), visit.StartsAtLT(s.EndsAt),
	)))
}

func shiftSessions(db *ent.Client, s *ent.Shift) *ent.TherapySessionQuery {
	return db.TherapySession.Query().Where(therapysession.Or(therapysession.ShiftIDEQ(s.ID), therapysession.And(
		therapysession.CoveringTherapistIDEQ(s.AccountID), therapysession.StartsAtGTE(s.StartsAt), therapysession.StartsAtLT(s.EndsAt),
	)))
}

func (f *Feature) possibleCovers(ctx context.Context, at time.Time, skill therapistskill.Skill, exclude ...int64) ([]care.AccountRef, error) {
	var working []int64
	err := f.DB.Shift.Query().Where(workingAt(at), shift.AccountIDNotIn(exclude...)).
		Select(shift.FieldAccountID).Scan(ctx, &working)
	if err != nil {
		return nil, err
	}
	var candidates *ent.AccountQuery
	if skill == "" {
		candidates = f.DB.Doctor.Query().Where(doctor.AccountIDIn(working...)).QueryAccount()
	} else {
		candidates = f.DB.TherapistSkill.Query().Where(
			therapistskill.TherapistIDIn(working...), therapistskill.SkillEQ(skill),
		).QueryTherapist()
	}
	rows, err := candidates.Where(care.WorksHere(), care.RegisteredOn(care.DateOf(at))).Order(ent.Asc(account.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]care.AccountRef, len(rows))
	for i, row := range rows {
		out[i] = care.ToAccountRef(row)
	}
	return out, nil
}
