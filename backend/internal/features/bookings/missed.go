package bookings

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/outage"
	"preludehealth/backend/ent/slotwaitlistentry"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// missVisit records that the patient didn't come, and has the reception phone them for another time.
func (f *Feature) missVisit(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[visitBody], error) {
	actor, cs, err := f.openVisit(ctx, acc, in.ID, reception)
	if err != nil {
		return nil, err
	}
	return f.changeVisit(ctx, cs, in.ID, func(db *ent.Client, v *ent.Visit) error {
		if v.Status == visit.StatusMissed {
			return nil
		}
		if err := requireBooked(v); err != nil {
			return err
		}
		if err := f.requireOver(*v.StartsAt, v.EndsAt); err != nil {
			return err
		}
		if err := v.Update().SetStatus(visit.StatusMissed).Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "visit.missed", "visit", v.ID); err != nil {
			return err
		}
		return f.askForNewTime(ctx, db, actor, cs, care.About{VisitID: v.ID})
	})
}

// missSession is missVisit for a therapy session. A missed session doesn't use up one of the order.
func (f *Feature) missSession(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[sessionBody], error) {
	return f.changeSession(ctx, acc, in.ID, func(db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession) error {
		if s.Status == therapysession.StatusMissed {
			return nil
		}
		if s.Status != therapysession.StatusBooked {
			return rest.Refuse("wrong_state", "Chỉ buổi tập đã đặt mới có thể đánh dấu vắng.")
		}
		if err := f.requireOver(s.StartsAt, &s.EndsAt); err != nil {
			return err
		}
		if err := s.Update().SetStatus(therapysession.StatusMissed).Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "therapy_session.missed", "therapy_session", s.ID); err != nil {
			return err
		}
		if err := f.askForNewTime(ctx, db, actor, cs, care.About{SessionID: s.ID}); err != nil {
			return err
		}
		if cs.Episode.HospitalizedAt != nil {
			return nil
		}
		return f.reportRepeatedSessions(ctx, db, cs, s.ID, therapysession.StatusMissed)
	}, reception)
}

// MarkMissed records as missed every session that ended without anybody checking the patient in.
func (f *Feature) MarkMissed(ctx context.Context) error {
	over, err := f.DB.TherapySession.Query().Where(
		therapysession.StatusEQ(therapysession.StatusBooked), therapysession.EndsAtLTE(f.Now()),
		therapysession.HasEpisodeWith(treatmentepisode.HospitalizedAtIsNil()),
	).All(ctx)
	if err != nil {
		return err
	}
	for _, s := range over {
		// While the clinic works on paper, the check-in may only be on paper.
		onPaper, err := f.DB.Outage.Query().Where(outage.ClosedAtIsNil(), outage.StartedAtLTE(s.EndsAt),
			outage.Or(outage.EndedAtIsNil(), outage.EndedAtGTE(s.StartsAt))).Exist(ctx)
		if err != nil {
			return err
		}
		if onPaper {
			continue
		}
		cs, err := f.Case(ctx, f.DB, s.EpisodeID)
		if err != nil {
			return err
		}
		if err := f.InTx(ctx, func(db *ent.Client) error { return f.markMissed(ctx, db, cs, s.ID) }); err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) markMissed(ctx context.Context, db *ent.Client, cs *care.Case, id uuid.UUID) error {
	if err := cs.Lock(ctx, db); err != nil {
		return err
	}
	s, err := db.TherapySession.Query().Where(therapysession.IDEQ(id)).ForUpdate().Only(ctx)
	if err != nil || s.Status != therapysession.StatusBooked {
		return err
	}
	if err := s.Update().SetStatus(therapysession.StatusMissed).Exec(ctx); err != nil {
		return err
	}
	entry := f.SystemEntry(cs, "therapy_session.missed", "therapy_session", id)
	if err := entry.Record(ctx, db); err != nil {
		return err
	}
	about := care.About{SessionID: id}
	err = db.CallTask.Update().Where(calltask.TherapySessionIDEQ(id), calltask.DoneAtIsNil()).SetDoneAt(f.Now()).Exec(ctx)
	if err != nil || cs.Episode.Status != treatmentepisode.StatusAdmitted {
		return err
	}
	if err := f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindRebook, about); err != nil {
		return err
	}
	return f.reportRepeatedSessions(ctx, db, cs, id, therapysession.StatusMissed)
}

// requireOver: until the end they may only be late.
func (f *Feature) requireOver(startsAt time.Time, endsAt *time.Time) error {
	if endsAt == nil {
		endsAt = &startsAt
	}
	if f.Now().Before(*endsAt) {
		return rest.Refuse("wrong_state", "Khung giờ này chưa kết thúc. Người bệnh có thể chỉ đến trễ.")
	}
	return nil
}

// askForNewTime replaces every call about the booking. Nobody is phoned once the treatment is over, or during a hospital
// stay.
func (f *Feature) askForNewTime(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, about care.About) error {
	if err := f.FinishCalls(ctx, db, about, actor.Account.ID); err != nil {
		return err
	}
	if cs.Episode != nil && (cs.Episode.Status != treatmentepisode.StatusAdmitted || cs.Episode.HospitalizedAt != nil) {
		return nil
	}
	return f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindRebook, about)
}

// StopTreatment frees every slot the episode still holds and drops the calls about it. It refuses while the patient is
// here for one of them.
func (f *Feature) StopTreatment(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case) error {
	ofVisit, ofSession := visit.EpisodeIDEQ(cs.Episode.ID), therapysession.EpisodeIDEQ(cs.Episode.ID)
	isHere, err := db.Visit.Query().Where(ofVisit, visit.StatusEQ(visit.StatusCheckedIn)).Exist(ctx)
	if err == nil && !isHere {
		isHere, err = db.TherapySession.Query().Where(ofSession, therapysession.StatusEQ(therapysession.StatusCheckedIn)).Exist(ctx)
	}
	if err != nil {
		return err
	}
	if isHere {
		return rest.Refuse("wrong_state", "Người bệnh đang có mặt. Hãy kết thúc lịch khám hoặc buổi tập trước.")
	}

	err = db.CallTask.Update().Where(calltask.DoneAtIsNil(), calltask.Or(
		calltask.EpisodeIDEQ(cs.Episode.ID), calltask.HasVisitWith(ofVisit), calltask.HasTherapySessionWith(ofSession),
		calltask.And(calltask.PatientIDEQ(cs.Patient.ID), calltask.KindEQ(calltask.KindSlotFree)),
	)).SetDoneAt(f.Now()).SetDoneBy(actor.Account.ID).Exec(ctx)
	if err != nil {
		return err
	}
	err = db.SlotWaitlistEntry.Update().Where(slotwaitlistentry.PatientIDEQ(cs.Patient.ID), slotwaitlistentry.EndedAtIsNil()).
		SetEndedAt(f.Now()).Exec(ctx)
	if err != nil {
		return err
	}

	sessions, err := db.TherapySession.Query().Where(
		ofSession, therapysession.StatusEQ(therapysession.StatusBooked), therapysession.EndsAtGT(f.Now()),
	).All(ctx)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if err := f.endSession(ctx, db, actor, cs, s, therapysession.CancelReasonTreatmentStopped, nil); err != nil {
			return err
		}
	}
	visits, err := db.Visit.Query().Where(ofVisit, visit.Or(
		visit.StatusEQ(visit.StatusPlanned), visit.And(visit.StatusEQ(visit.StatusBooked), visit.EndsAtGT(f.Now())),
	)).All(ctx)
	if err != nil {
		return err
	}
	for _, v := range visits {
		err := v.Update().SetStatus(visit.StatusCancelled).SetCancelReason(visit.CancelReasonTreatmentStopped).
			SetCancelledBy(actor.Account.ID).SetCancelledAt(f.Now()).Exec(ctx)
		if err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "visit.cancelled", "visit", v.ID); err != nil {
			return err
		}
		if v.StartsAt == nil {
			continue
		}
		if err := f.offerSlot(ctx, db, waitsForVisit, care.Or0(v.ShiftID), v.DoctorID, *v.StartsAt, cs.Patient.ID); err != nil {
			return err
		}
	}
	return nil
}
