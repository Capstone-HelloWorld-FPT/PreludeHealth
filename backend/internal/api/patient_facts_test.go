package api_test

import (
	"strings"
	"testing"

	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/rbac"
)

func TestWhoeverSeesEveryPatientReadsTheirNextAndLastAppointment(t *testing.T) {
	p := newApp(t).treat()
	desk, url := p.person(rbac.PatientsView), "/api/patients/"+p.patient.ID.String()
	p.get(desk, url).want(200).is("patient.appointments.next", nil).is("patient.appointments.last", nil)

	at := func(days int, kind visit.Kind, status visit.Status) {
		start := p.clinic.Now().AddDate(0, 0, days)
		p.db.Visit.Create().SetPatientID(p.patient.ID).SetDoctorID(p.doctor.id).SetKind(kind).SetStatus(status).
			SetStartsAt(start).SetEndsAt(start.Add(hours / 2)).SetCreatedBy(p.doctor.id).ExecX(ctx)
	}
	at(-20, visit.KindFirst, visit.StatusCompleted)
	at(-10, visit.KindReview, visit.StatusCompleted)
	at(-2, visit.KindFollowUp, visit.StatusMissed)
	at(1, visit.KindFollowUp, visit.StatusCancelled)
	at(5, visit.KindFollowUp, visit.StatusBooked)
	at(9, visit.KindReview, visit.StatusBooked)
	p.get(desk, url).want(200).is("patient.appointments.next.kind", "follow_up").
		is("patient.appointments.next.staff.id", p.doctor.id).is("patient.appointments.last.kind", "review")

	physio := p.therapist("physical")
	p.session(p.order("assessment"), p.openSlot(physio, 48*hours))
	shown := p.get(desk, url).want(200).is("patient.appointments.next.kind", "therapy_session").
		is("patient.appointments.next.staff.id", physio.id)
	for _, clinical := range []string{"I63", "condition", "assessment", "order", "barthel"} {
		p.check(!strings.Contains(shown.Body.String(), clinical), "the reception reads "+clinical)
	}
	p.get(p.doctor, url).want(200).is("patient.appointments", nil)
}

func TestOnlyWhoeverSeesEveryPatientReadsHowToReachTheRepresentative(t *testing.T) {
	p, desk := atTheDesk(t)
	p.assess(p.doctor, false).want(201)
	p.post(desk, p.about("/representatives"), p.represented(desk, M{"phone": "0901234567"})).want(201)

	p.get(desk, p.about("")).want(200).is("patient.decision_maker.relationship", "Con").
		is("patient.decision_maker.phone", "0901234567")
	p.get(p.doctor, p.about("")).want(200).is("patient.decision_maker.name", "Trần Bình").
		is("patient.decision_maker.relationship", nil).is("patient.decision_maker.phone", nil)
}
