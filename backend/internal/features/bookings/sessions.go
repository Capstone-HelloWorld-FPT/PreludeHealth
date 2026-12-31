package bookings

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type SessionDTO struct {
	ID                uuid.UUID        `json:"id"`
	Patient           care.PatientRef  `json:"patient"`
	EpisodeID         uuid.UUID        `json:"episode_id"`
	OrderID           uuid.UUID        `json:"order_id"`
	Therapist         care.AccountRef  `json:"therapist"`
	CoveringTherapist *care.AccountRef `json:"covering_therapist"`
	StartsAt          time.Time        `json:"starts_at"`
	EndsAt            time.Time        `json:"ends_at"`
	Status            string           `json:"status" enum:"booked,checked_in,recorded,not_done,missed,cancelled"`
	IsAssessmentOnly  bool             `json:"is_assessment_only"`
}

type sessionBody struct {
	Session SessionDTO `json:"session"`
}

func toSessionDTO(s *ent.TherapySession, patient care.PatientRef, people care.People) SessionDTO {
	return SessionDTO{
		ID: s.ID, Patient: patient, EpisodeID: s.EpisodeID, OrderID: s.OrderID,
		Therapist: people.Account(s.TherapistID), CoveringTherapist: people.Optional(s.CoveringTherapistID),
		StartsAt: s.StartsAt, EndsAt: s.EndsAt, Status: string(s.Status), IsAssessmentOnly: s.IsAssessmentOnly,
	}
}

type SessionListInput struct {
	rest.Page
	From string `query:"from" required:"true" format:"date"`
	To   string `query:"to" required:"true" format:"date"`
}

type sessionsBody struct {
	Sessions   []SessionDTO `json:"sessions" doc:"In the order they were booked, without the old times of moved sessions"`
	NextCursor *string      `json:"next_cursor"`
}

// listSessions shows every session to the reception; to a therapist, those with their own patients and those they cover. A
// therapist who only scores a patient sees just the sessions for that.
func (f *Feature) listSessions(ctx context.Context, acc *ent.Account, in *SessionListInput) (*rest.Body[sessionsBody], error) {
	from, to := care.ParseDay(in.From), care.ParseDay(in.To)
	query := f.DB.TherapySession.Query().Where(
		therapysession.StartsAtGTE(care.StartOf(from)), therapysession.StartsAtLT(care.StartOf(to.AddDate(0, 0, 1))),
		therapysession.Or(therapysession.CancelReasonIsNil(), therapysession.CancelReasonNEQ(therapysession.CancelReasonRescheduled)),
	).Order(ent.Asc(therapysession.FieldID)).Limit(in.Limit + 1).
		WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() })

	seesAll, err := f.Holds(ctx, acc, rbac.AppointmentsManage)
	if err != nil {
		return nil, err
	}
	if !seesAll {
		if err := f.RequirePermission(ctx, acc, rbac.RoadmapsView); err != nil {
			return nil, err
		}
		isTreating := therapysession.HasEpisodeWith(care.TreatsAsTherapist(acc.ID))
		isAssessing := therapysession.And(
			therapysession.IsAssessmentOnlyEQ(true), therapysession.HasEpisodeWith(care.AssessesAsTherapist(acc.ID)),
		)
		query.Where(therapysession.Or(
			therapysession.And(therapysession.TherapistIDEQ(acc.ID), therapysession.Or(isTreating, isAssessing)),
			therapysession.CoveringTherapistIDEQ(acc.ID),
		))
	}
	query.Where(therapysession.HasEpisodeWith(treatmentepisode.HasPatientWith(care.NotOwn(acc.ID))))
	if cursor, ok := in.After(); ok {
		query.Where(therapysession.IDGT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(in.Page, rows, func(s *ent.TherapySession) uuid.UUID { return s.ID })
	var accounts []int64
	for _, s := range rows {
		accounts = append(accounts, s.TherapistID, care.Or0(s.CoveringTherapistID))
	}
	people, err := care.LoadPeople(ctx, f.DB, accounts, nil)
	if err != nil {
		return nil, err
	}
	out := make([]SessionDTO, len(rows))
	for i, s := range rows {
		out[i] = toSessionDTO(s, care.ToPatientRef(s.Edges.Episode.Edges.Patient), people)
	}
	return rest.OK(sessionsBody{out, next})
}

// changeSession checks that the account may, then runs change on the session while nobody else can change it.
func (f *Feature) changeSession(
	ctx context.Context, acc *ent.Account, id uuid.UUID,
	change func(db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession) error, allowed ...care.Party,
) (*rest.Body[sessionBody], error) {
	session, err := f.DB.TherapySession.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	cs, err := f.Case(ctx, f.DB, session.EpisodeID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "therapy_session", id, allowed...)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		s, err := db.TherapySession.Query().Where(therapysession.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		return change(db, actor, cs, s)
	})
	if err != nil {
		return nil, err
	}

	return f.showSession(ctx, id, cs)
}

func (f *Feature) showSession(ctx context.Context, id uuid.UUID, cs *care.Case) (*rest.Body[sessionBody], error) {
	session, err := f.DB.TherapySession.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	people, err := care.LoadPeople(ctx, f.DB, []int64{session.TherapistID, care.Or0(session.CoveringTherapistID)}, nil)
	if err != nil {
		return nil, err
	}
	return rest.OK(sessionBody{toSessionDTO(session, care.ToPatientRef(cs.Patient), people)})
}

func (f *Feature) requireSessionChangeable(ctx context.Context, db *ent.Client, actor care.Actor, s *ent.TherapySession) error {
	if s.Status != therapysession.StatusBooked {
		return rest.Refuse("wrong_state", "Chỉ buổi tập đã đặt mới có thể thay đổi.")
	}
	return f.requireInTime(ctx, db, actor, s.StartsAt)
}

// moveSession moves it to a slot of the therapist responsible now, and keeps the old time as moveVisit does.
func (f *Feature) moveSession(ctx context.Context, acc *ent.Account, in *MoveInput) (*rest.Body[sessionBody], error) {
	return f.changeSession(ctx, acc, in.ID.ID, func(db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession) error {
		if s.Status == therapysession.StatusBooked && s.ShiftID == in.Body.ShiftID && s.StartsAt.Equal(in.Body.StartsAt) {
			return nil
		}
		if err := f.requireSessionChangeable(ctx, db, actor, s); err != nil {
			return err
		}
		if err := cs.RequireActive(); err != nil {
			return err
		}
		order, err := db.TherapyOrder.Get(ctx, s.OrderID)
		if err != nil {
			return err
		}
		if order.Status != therapyorder.StatusAssigned {
			return rest.Refuse("wrong_state", "Chỉ định này chưa có kỹ thuật viên hoặc đã kết thúc.")
		}
		slot, err := f.hold(ctx, db, in.Body)
		if err != nil {
			return err
		}
		responsible, err := care.OpenAssignment(ctx, db, order)
		if err != nil {
			return err
		}
		if responsible == nil || *responsible.TherapistID != slot.AccountID {
			return rest.Invalid("shift_id", "Hãy chọn ca làm việc của kỹ thuật viên phụ trách người bệnh.")
		}

		// The chain continues through the copy, and each session is replaced only once.
		if err := s.Update().ClearReplacesSessionID().Exec(ctx); err != nil {
			return err
		}
		old, err := db.TherapySession.Create().SetEpisodeID(s.EpisodeID).SetOrderID(s.OrderID).SetTherapistID(s.TherapistID).
			SetNillableCoveringTherapistID(s.CoveringTherapistID).SetIsAssessmentOnly(s.IsAssessmentOnly).SetShiftID(s.ShiftID).
			SetStartsAt(s.StartsAt).SetEndsAt(s.EndsAt).SetStatus(therapysession.StatusCancelled).
			SetCancelReason(therapysession.CancelReasonRescheduled).SetCancelledBy(acc.ID).SetCancelledAt(f.Now()).
			SetNillableReplacesSessionID(s.ReplacesSessionID).SetCreatedBy(s.CreatedBy).
			Save(ctx)
		if err != nil {
			return err
		}
		moved, err := s.Update().SetReplacesSessionID(old.ID).SetTherapistID(slot.AccountID).ClearCoveringTherapistID().
			SetShiftID(slot.ShiftID).SetStartsAt(slot.StartsAt).SetEndsAt(slot.EndsAt).Save(ctx)
		if err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "therapy_session.moved", "therapy_session", s.ID); err != nil {
			return err
		}
		if err := f.FinishCalls(ctx, db, care.About{SessionID: s.ID}, acc.ID, calltask.KindRebook); err != nil {
			return err
		}
		err = f.tellAboutSession(ctx, db, actor, cs, moved, "Buổi tập đã đổi giờ", s.TherapistID, care.Or0(s.CoveringTherapistID))
		if err != nil {
			return err
		}
		return f.offerSlot(ctx, db, waitsForSession, s.ShiftID, s.TherapistID, s.StartsAt, cs.Patient.ID)
	}, reception, decider)
}

func (f *Feature) cancelSession(ctx context.Context, acc *ent.Account, in *CancelInput) (*rest.Body[sessionBody], error) {
	return f.changeSession(ctx, acc, in.ID.ID, func(db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession) error {
		if err := requireOwnReason(actor, in.Body.Reason); err != nil || s.Status == therapysession.StatusCancelled {
			return err
		}
		if err := f.requireSessionChangeable(ctx, db, actor, s); err != nil {
			return err
		}
		if err := f.endSession(ctx, db, actor, cs, s, therapysession.CancelReason(in.Body.Reason), in.Body.Note); err != nil {
			return err
		}
		if err := f.tellAboutSession(ctx, db, actor, cs, s, "Buổi tập đã hủy"); err != nil {
			return err
		}
		return f.reportRepeatedSessions(ctx, db, cs, s.ID, therapysession.StatusCancelled)
	}, reception, decider)
}

// endSession cancels the session, closes the calls about it and offers its slot to whoever waits.
func (f *Feature) endSession(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession,
	reason therapysession.CancelReason, note *string,
) error {
	err := s.Update().SetStatus(therapysession.StatusCancelled).SetCancelReason(reason).SetNillableCancelNote(note).
		SetCancelledBy(actor.Account.ID).SetCancelledAt(f.Now()).Exec(ctx)
	if err != nil {
		return err
	}
	if err := f.Log(ctx, db, actor, cs, "therapy_session.cancelled", "therapy_session", s.ID); err != nil {
		return err
	}
	if err := f.FinishCalls(ctx, db, care.About{SessionID: s.ID}, actor.Account.ID); err != nil {
		return err
	}
	return f.offerSlot(ctx, db, waitsForSession, s.ShiftID, s.TherapistID, s.StartsAt, cs.Patient.ID)
}

// UpcomingSessions are the ones still booked for an order.
func (f *Feature) UpcomingSessions(ctx context.Context, db *ent.Client, orderIDs ...uuid.UUID) ([]*ent.TherapySession, error) {
	return db.TherapySession.Query().Where(
		therapysession.OrderIDIn(orderIDs...), therapysession.StatusEQ(therapysession.StatusBooked),
		therapysession.StartsAtGT(f.Now()),
	).Order(ent.Asc(therapysession.FieldStartsAt)).All(ctx)
}

// StopSessions cancels what is still booked for an order the doctor cancelled, and tells the patient's side once.
func (f *Feature) StopSessions(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, orderID uuid.UUID) error {
	sessions, err := f.UpcomingSessions(ctx, db, orderID)
	if err != nil {
		return err
	}
	return f.stopSessions(ctx, db, actor, cs, sessions, "Bác sĩ hủy chỉ định")
}

// FinishAssessment closes the sessions of an order that was just scored: the one the patient is here for is done, and
// those they no longer need are cancelled. Nobody could close them later, because the therapist loses access.
func (f *Feature) FinishAssessment(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, orderID uuid.UUID) error {
	ofOrder := therapysession.OrderIDEQ(orderID)
	open, err := db.TherapySession.Query().Where(ofOrder, therapysession.StatusEQ(therapysession.StatusCheckedIn)).All(ctx)
	if err != nil {
		return err
	}
	for _, s := range open {
		err := s.Update().SetStatus(therapysession.StatusRecorded).SetRecordedBy(actor.Account.ID).SetRecordedAt(f.Now()).Exec(ctx)
		if err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "therapy_session.recorded", "therapy_session", s.ID); err != nil {
			return err
		}
	}

	unneeded, err := db.TherapySession.Query().Where(
		ofOrder, therapysession.StatusEQ(therapysession.StatusBooked), therapysession.EndsAtGT(f.Now()),
	).Order(ent.Asc(therapysession.FieldStartsAt)).All(ctx)
	if err != nil {
		return err
	}
	return f.stopSessions(ctx, db, actor, cs, unneeded, "Đã lưu điểm lượng giá")
}

// stopSessions needs the sessions in the order they start.
func (f *Feature) stopSessions(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, sessions []*ent.TherapySession, note string,
) error {
	if len(sessions) == 0 {
		return nil
	}
	for _, s := range sessions {
		if err := f.endSession(ctx, db, actor, cs, s, therapysession.CancelReasonTreatmentStopped, &note); err != nil {
			return err
		}
		err := f.Tell(ctx, db, care.Notice{
			Type: "booking.cancelled", Title: "Lịch đã hủy", Body: "Một lịch của bạn đã hủy. Mở ứng dụng để xem.",
		}, s.TherapistID, care.Or0(s.CoveringTherapistID))
		if err != nil {
			return err
		}
	}
	isSoon, err := f.isSoon(ctx, db, sessions[0].StartsAt)
	if err != nil {
		return err
	}
	return f.TellOrCall(ctx, db, cs.Patient, sessionNews("Buổi tập đã hủy"), isSoon, calltask.KindTellChange, care.About{EpisodeID: cs.Episode.ID})
}

func sessionNews(title string) care.Notice {
	return care.Notice{Type: "session.changed", Title: title, Body: "Lịch tập có thay đổi. Mở ứng dụng để xem."}
}

// tellAboutSession is tellAboutVisit for a session.
func (f *Feature) tellAboutSession(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession, title string, earlier ...int64,
) error {
	news := sessionNews(title)
	if err := f.Tell(ctx, db, news, append(earlier, s.TherapistID, care.Or0(s.CoveringTherapistID))...); err != nil || actor.IsPatientSide() {
		return err
	}
	isSoon, err := f.isSoon(ctx, db, s.StartsAt)
	if err != nil {
		return err
	}
	return f.TellOrCall(ctx, db, cs.Patient, news, isSoon, calltask.KindTellChange, care.About{SessionID: s.ID})
}

func (f *Feature) reportRepeatedSessions(
	ctx context.Context, db *ent.Client, cs *care.Case, sessionID uuid.UUID, status therapysession.Status,
) error {
	limit, isSet, err := settings.NumberIfSet(ctx, db, "missed_sessions_limit")
	if err != nil || !isSet {
		return err
	}
	// What the clinic cancelled or only moved doesn't count, and doesn't break the run either.
	sessions, err := db.TherapySession.Query().Where(
		therapysession.EpisodeIDEQ(cs.Episode.ID),
		therapysession.Or(therapysession.CancelReasonIsNil(), therapysession.CancelReasonNotIn(
			therapysession.CancelReasonClinicProblem, therapysession.CancelReasonRescheduled, therapysession.CancelReasonTreatmentStopped,
		)),
	).Order(ent.Asc(therapysession.FieldStartsAt, therapysession.FieldID)).All(ctx)
	if err != nil {
		return err
	}
	run, isInRun := 0, false
	for _, s := range sessions {
		if s.Status == status {
			run++
			isInRun = isInRun || s.ID == sessionID
		} else if isInRun {
			break
		} else {
			run = 0
		}
	}
	if !isInRun || run < limit {
		return nil
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	notice := care.Notice{
		Type: "session.cancelled_repeatedly", Title: "Người bệnh hủy nhiều buổi tập liền",
		Body: "Một người bệnh đã hủy nhiều buổi tập liền nhau. Mở ứng dụng để xem.",
	}
	if status == therapysession.StatusMissed {
		notice = care.Notice{
			Type: "session.missed_repeatedly", Title: "Người bệnh vắng nhiều buổi tập liền",
			Body: "Một người bệnh đã vắng nhiều buổi tập liền nhau. Mở ứng dụng để xem.",
		}
	}
	if err := f.Tell(ctx, db, notice, doctor); err != nil {
		return err
	}
	return f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindAskWhyCancelled, care.About{EpisodeID: cs.Episode.ID})
}
