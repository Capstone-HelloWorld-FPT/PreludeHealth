package bookings

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type AppointmentDTO struct {
	Kind      string          `json:"kind" enum:"visit,therapy_session"`
	ID        uuid.UUID       `json:"id"`
	Patient   care.PatientRef `json:"patient"`
	Staff     care.AccountRef `json:"staff"`
	StartsAt  time.Time       `json:"starts_at"`
	EndsAt    time.Time       `json:"ends_at"`
	Status    string          `json:"status"`
	MayChange bool            `json:"may_change" doc:"Whether the caller may move or cancel it here"`
	MayChoose bool            `json:"may_choose" doc:"Whether another doctor covers the visit and the caller still has to keep the day or ask for another"`
}

type AppointmentsInput struct {
	PatientID string `query:"patient_id" format:"uuid" doc:"Left out for the caller's own calendar, or that of the patient they decide for"`
	From      string `query:"from" format:"date" doc:"Today when left out"`
}

type appointmentsBody struct {
	Appointments []AppointmentDTO `json:"appointments" doc:"Earliest first, without the old times of moved ones"`
}

func (f *Feature) myAppointments(ctx context.Context, acc *ent.Account, in *AppointmentsInput) (*rest.Body[appointmentsBody], error) {
	var person *ent.Patient
	var err error
	if id, parseErr := uuid.Parse(in.PatientID); parseErr == nil {
		person, err = f.DB.Patient.Get(ctx, id)
	} else {
		person, err = f.PatientOf(ctx, acc.ID)
	}
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, person, "patient", person.ID, decider,
		care.Party{Relation: care.Patient}, care.Party{Relation: care.Caregiver, Group: care.ScheduleGroup})
	if err != nil {
		return nil, err
	}
	from := f.Today()
	if in.From != "" {
		from = care.ParseDay(in.From)
	}

	visits, err := f.DB.Visit.Query().Where(
		visit.PatientIDEQ(person.ID), visit.StartsAtGTE(care.StartOf(from)),
		visit.Or(visit.CancelReasonIsNil(), visit.CancelReasonNEQ(visit.CancelReasonRescheduled)),
	).WithDoctor().WithCoveringDoctor().All(ctx)
	if err != nil {
		return nil, err
	}
	sessions, err := f.DB.TherapySession.Query().Where(
		therapysession.HasEpisodeWith(treatmentepisode.PatientIDEQ(person.ID)), therapysession.StartsAtGTE(care.StartOf(from)),
		therapysession.Or(therapysession.CancelReasonIsNil(), therapysession.CancelReasonNEQ(therapysession.CancelReasonRescheduled)),
	).WithTherapist().WithCoveringTherapist().All(ctx)
	if err != nil {
		return nil, err
	}

	out := []AppointmentDTO{}
	for _, v := range visits {
		out = append(out, AppointmentDTO{
			Kind: "visit", ID: v.ID, Staff: whoComes(v.Edges.Doctor, v.Edges.CoveringDoctor),
			StartsAt: *v.StartsAt, EndsAt: *v.EndsAt, Status: string(v.Status),
			MayChoose: actor.Is(care.Decider) && v.Status == visit.StatusBooked && v.StartsAt.After(f.Now()) &&
				v.PatientChoice != nil && *v.PatientChoice == visit.PatientChoiceWaiting,
		})
	}
	for _, s := range sessions {
		out = append(out, AppointmentDTO{
			Kind: "therapy_session", ID: s.ID, Staff: whoComes(s.Edges.Therapist, s.Edges.CoveringTherapist),
			StartsAt: s.StartsAt, EndsAt: s.EndsAt, Status: string(s.Status),
		})
	}
	slices.SortFunc(out, func(a, b AppointmentDTO) int { return a.StartsAt.Compare(b.StartsAt) })
	hours, isSet, err := settings.NumberIfSet(ctx, f.DB, "late_change_hours")
	if err != nil {
		return nil, err
	}
	mayChangeFrom := f.Now().Add(time.Duration(hours) * time.Hour)
	for i := range out {
		out[i].Patient = care.ToPatientRef(person)
		out[i].MayChange = isSet && actor.Is(care.Decider) && out[i].Status == "booked" && !out[i].StartsAt.Before(mayChangeFrom)
	}
	return rest.OK(appointmentsBody{out})
}

func whoComes(usual, covering *ent.Account) care.AccountRef {
	if covering != nil {
		usual = covering
	}
	return care.ToAccountRef(usual)
}
