package patients

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
)

type AppointmentNoteDTO struct {
	Kind     string          `json:"kind" enum:"first,follow_up,review,therapy_session"`
	StartsAt time.Time       `json:"starts_at"`
	Staff    care.AccountRef `json:"staff" doc:"Who sees them: the one covering, when somebody does"`
}

type AppointmentNotesDTO struct {
	Next *AppointmentNoteDTO `json:"next" doc:"The first one still to come. Nothing when none is booked"`
	Last *AppointmentNoteDTO `json:"last" doc:"The last one they came to. Nothing when they never came"`
}

func (f *Feature) appointmentsOf(ctx context.Context, patientID uuid.UUID) (*AppointmentNotesDTO, error) {
	visits := func() *ent.VisitQuery {
		return f.DB.Visit.Query().Where(visit.PatientIDEQ(patientID)).WithDoctor().WithCoveringDoctor()
	}
	sessions := func() *ent.TherapySessionQuery {
		return f.DB.TherapySession.Query().Where(therapysession.HasEpisodeWith(treatmentepisode.PatientIDEQ(patientID))).
			WithTherapist().WithCoveringTherapist()
	}
	nextVisit, err := visits().Where(visit.StatusEQ(visit.StatusBooked), visit.EndsAtGT(f.Now())).
		Order(ent.Asc(visit.FieldStartsAt)).First(ctx)
	if ent.MaskNotFound(err) != nil {
		return nil, err
	}
	nextSession, err := sessions().Where(therapysession.StatusEQ(therapysession.StatusBooked), therapysession.EndsAtGT(f.Now())).
		Order(ent.Asc(therapysession.FieldStartsAt)).First(ctx)
	if ent.MaskNotFound(err) != nil {
		return nil, err
	}
	lastVisit, err := visits().Where(visit.StatusIn(visit.StatusCheckedIn, visit.StatusCompleted)).
		Order(ent.Desc(visit.FieldStartsAt)).First(ctx)
	if ent.MaskNotFound(err) != nil {
		return nil, err
	}
	came := therapysession.StatusIn(therapysession.StatusCheckedIn, therapysession.StatusRecorded, therapysession.StatusNotDone)
	lastSession, err := sessions().Where(came).Order(ent.Desc(therapysession.FieldStartsAt)).First(ctx)
	if ent.MaskNotFound(err) != nil {
		return nil, err
	}

	notes := &AppointmentNotesDTO{Next: visitNote(nextVisit), Last: visitNote(lastVisit)}
	if other := sessionNote(nextSession); other != nil && (notes.Next == nil || other.StartsAt.Before(notes.Next.StartsAt)) {
		notes.Next = other
	}
	if other := sessionNote(lastSession); other != nil && (notes.Last == nil || other.StartsAt.After(notes.Last.StartsAt)) {
		notes.Last = other
	}
	return notes, nil
}

func visitNote(v *ent.Visit) *AppointmentNoteDTO {
	if v == nil {
		return nil
	}
	return note(string(v.Kind), *v.StartsAt, v.Edges.Doctor, v.Edges.CoveringDoctor)
}

func sessionNote(s *ent.TherapySession) *AppointmentNoteDTO {
	if s == nil {
		return nil
	}
	return note("therapy_session", s.StartsAt, s.Edges.Therapist, s.Edges.CoveringTherapist)
}

func note(kind string, startsAt time.Time, usual, covering *ent.Account) *AppointmentNoteDTO {
	if covering != nil {
		usual = covering
	}
	return &AppointmentNoteDTO{Kind: kind, StartsAt: startsAt, Staff: care.ToAccountRef(usual)}
}
