package shifts

import (
	"context"
	"errors"
	"slices"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type CloseInput struct {
	rest.ID
	KeepBookings bool `query:"keep_bookings" doc:"Keep affected bookings and ask the reception to rebook them"`
}

var errBookingsChanged = errors.New("shift bookings changed before locking")

func (f *Feature) cancel(ctx context.Context, acc *ent.Account, in *CloseInput) (*struct{}, error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicShiftsManage); err != nil {
		return nil, err
	}
	return nil, f.retryClosing(ctx, func(db *ent.Client) error {
		return f.closeShift(ctx, db, acc, in)
	})
}

// retryClosing starts again when a booking appeared before its shift was locked.
func (f *Feature) retryClosing(ctx context.Context, closeIn func(db *ent.Client) error) error {
	for range 4 {
		if err := f.InTx(ctx, closeIn); !errors.Is(err, errBookingsChanged) {
			return err
		}
	}
	return rest.Refuse("shift_changed", "Lịch hẹn trong ca vừa thay đổi. Hãy thử lại.")
}

func (f *Feature) closeShift(ctx context.Context, db *ent.Client, acc *ent.Account, in *CloseInput) error {
	s, err := db.Shift.Get(ctx, in.ID.ID)
	if err != nil || s.CancelledAt != nil {
		return err
	}
	// Lock episodes, patients and bookings before the shift so moves can finish before we insert calls.
	// Retry if someone booked or assigned a cover before we got the shift lock.
	before, err := readShiftBookings(ctx, db, s)
	if err != nil {
		return err
	}
	if err := before.lock(ctx, db); err != nil {
		return err
	}
	s, err = db.Shift.Query().Where(shift.IDEQ(s.ID)).ForUpdate(sql.WithLockClause("FOR NO KEY UPDATE")).Only(ctx)
	if err != nil || s.CancelledAt != nil {
		return err
	}
	current, err := readShiftBookings(ctx, db, s)
	if err != nil {
		return err
	}
	affected, err := current.affected(before, s, f.Now())
	if err != nil {
		return err
	}
	if !s.EndsAt.After(f.Now()) {
		return rest.Refuse("wrong_state", "Ca làm việc này đã qua.")
	}
	if len(affected.visits)+len(affected.sessions) != 0 && !in.KeepBookings {
		return rest.Refuse("shift_booked", "Ca làm việc này còn lịch hẹn cần dời hoặc bố trí người thay.")
	}
	if err := f.rebook(ctx, db, acc, affected); err != nil {
		return err
	}
	if err := s.Update().SetCancelledAt(f.Now()).Exec(ctx); err != nil {
		return err
	}
	return audit.By(acc.ID, "shift.cancelled").On("shift", s.ID).Record(ctx, db)
}

type shiftBookings struct {
	visits   []*ent.Visit
	sessions []*ent.TherapySession
}

func readShiftBookings(ctx context.Context, db *ent.Client, s *ent.Shift) (shiftBookings, error) {
	var rows shiftBookings
	var err error
	rows.visits, err = shiftVisits(db, s).Where(visit.StatusIn(visit.StatusBooked, visit.StatusCheckedIn)).
		Select(visit.FieldID, visit.FieldEpisodeID, visit.FieldPatientID, visit.FieldStatus, visit.FieldStartsAt, visit.FieldEndsAt, visit.FieldCoveringDoctorID).All(ctx)
	if err != nil {
		return rows, err
	}
	rows.sessions, err = shiftSessions(db, s).Where(therapysession.StatusIn(therapysession.StatusBooked, therapysession.StatusCheckedIn)).
		Select(therapysession.FieldID, therapysession.FieldEpisodeID, therapysession.FieldStatus, therapysession.FieldStartsAt, therapysession.FieldEndsAt, therapysession.FieldCoveringTherapistID).
		WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.Select(treatmentepisode.FieldPatientID) }).All(ctx)
	return rows, err
}

// standsIn says whether this person covers for somebody else at a time that is lost.
func (rows shiftBookings) standsIn(accountID int64, isLost func(at time.Time) bool) bool {
	return slices.ContainsFunc(rows.visits, func(v *ent.Visit) bool {
		return care.Or0(v.CoveringDoctorID) == accountID && isLost(*v.StartsAt)
	}) || slices.ContainsFunc(rows.sessions, func(s *ent.TherapySession) bool {
		return care.Or0(s.CoveringTherapistID) == accountID && isLost(s.StartsAt)
	})
}

func (rows shiftBookings) lock(ctx context.Context, db *ent.Client) error {
	var visits, sessions, episodes, patients []uuid.UUID
	for _, v := range rows.visits {
		visits = append(visits, v.ID)
		patients = append(patients, v.PatientID)
		if v.EpisodeID != nil {
			episodes = append(episodes, *v.EpisodeID)
		}
	}
	for _, s := range rows.sessions {
		sessions = append(sessions, s.ID)
		episodes = append(episodes, s.EpisodeID)
		patients = append(patients, s.Edges.Episode.PatientID)
	}
	// Clearing covers updates only non-key columns, so call tasks can still take foreign-key locks.
	noKeyUpdate := sql.WithLockClause("FOR NO KEY UPDATE")
	if _, err := db.TreatmentEpisode.Query().Where(treatmentepisode.IDIn(episodes...)).
		Order(ent.Asc(treatmentepisode.FieldID)).ForUpdate(noKeyUpdate).IDs(ctx); err != nil {
		return err
	}
	if _, err := db.Patient.Query().Where(patient.IDIn(patients...)).
		Order(ent.Asc(patient.FieldID)).ForShare(sql.WithLockClause("FOR KEY SHARE")).IDs(ctx); err != nil {
		return err
	}
	if _, err := db.Visit.Query().Where(visit.IDIn(visits...)).Order(ent.Asc(visit.FieldID)).ForUpdate(noKeyUpdate).IDs(ctx); err != nil {
		return err
	}
	_, err := db.TherapySession.Query().Where(therapysession.IDIn(sessions...)).
		Order(ent.Asc(therapysession.FieldID)).ForUpdate(noKeyUpdate).IDs(ctx)
	return err
}

func (rows shiftBookings) affected(before shiftBookings, s *ent.Shift, now time.Time) (shiftBookings, error) {
	lockedVisits, lockedSessions := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, v := range before.visits {
		lockedVisits[v.ID] = true
	}
	for _, session := range before.sessions {
		lockedSessions[session.ID] = true
	}

	var affected shiftBookings
	patientHere := rest.Refuse("shift_booked", "Người bệnh đang có mặt. Hãy kết thúc lịch khám hoặc buổi tập trước khi đóng ca.")
	for _, v := range rows.visits {
		if v.CoveringDoctorID != nil && *v.CoveringDoctorID != s.AccountID {
			continue
		}
		if !lockedVisits[v.ID] {
			return shiftBookings{}, errBookingsChanged
		}
		if v.Status == visit.StatusCheckedIn {
			return shiftBookings{}, patientHere
		}
		if v.EndsAt.After(now) {
			affected.visits = append(affected.visits, v)
		}
	}
	for _, session := range rows.sessions {
		if session.CoveringTherapistID != nil && *session.CoveringTherapistID != s.AccountID {
			continue
		}
		if !lockedSessions[session.ID] {
			return shiftBookings{}, errBookingsChanged
		}
		if session.Status == therapysession.StatusCheckedIn {
			return shiftBookings{}, patientHere
		}
		if session.EndsAt.After(now) {
			affected.sessions = append(affected.sessions, session)
		}
	}
	return affected, nil
}

func (f *Feature) rebook(ctx context.Context, db *ent.Client, acc *ent.Account, rows shiftBookings) error {
	for _, v := range rows.visits {
		if v.CoveringDoctorID != nil {
			if err := v.Update().ClearCoveringDoctorID().ClearPatientChoice().Exec(ctx); err != nil {
				return err
			}
			entry := audit.By(acc.ID, "visit.cover_ended").On("visit", v.ID)
			entry.PatientID, entry.EpisodeID = &v.PatientID, v.EpisodeID
			if err := entry.Record(ctx, db); err != nil {
				return err
			}
			// There is no covering doctor left to choose.
			if err := f.FinishCalls(ctx, db, care.About{VisitID: v.ID}, acc.ID, calltask.KindChooseDay); err != nil {
				return err
			}
		}
		if err := f.AskToCall(ctx, db, v.PatientID, calltask.KindRebook, care.About{VisitID: v.ID}); err != nil {
			return err
		}
	}
	for _, s := range rows.sessions {
		patientID := s.Edges.Episode.PatientID
		if s.CoveringTherapistID != nil {
			if err := s.Update().ClearCoveringTherapistID().Exec(ctx); err != nil {
				return err
			}
			entry := audit.By(acc.ID, "therapy_session.cover_ended").On("therapy_session", s.ID)
			entry.PatientID, entry.EpisodeID = &patientID, &s.EpisodeID
			if err := entry.Record(ctx, db); err != nil {
				return err
			}
		}
		if err := f.AskToCall(ctx, db, patientID, calltask.KindRebook, care.About{SessionID: s.ID}); err != nil {
			return err
		}
	}
	return nil
}
