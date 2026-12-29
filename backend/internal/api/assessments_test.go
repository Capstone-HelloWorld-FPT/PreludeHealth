package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

// assessor is a therapist the reception assigned to a new assessment order.
func (t *treated) assessor(skill therapistskill.Skill) (person, uuid.UUID) {
	t.Helper()
	scorer := t.therapist(skill)
	t.allow(scorer, rbac.TherapySessionsRecord)
	t.openSlot(scorer, 48*hours)
	body := newOrder("assessment")
	body["skill"] = string(skill)
	order := t.post(t.doctor, t.path("/therapy-orders"), body).want(201).id("order.id")
	t.put(t.person(deskMay...), orderPath(order, "/therapist"), M{"therapist_id": scorer.id}).want(200)
	return scorer, order
}

func sessionPath(id uuid.UUID, rest string) string {
	return "/api/therapy-sessions/" + id.String() + rest
}

func TestAnOrderIsLoggedWithItsKind(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	for _, kind := range []string{"assessment", "therapy"} {
		order := p.order(kind)
		entry := p.db.AccessLog.Query().
			Where(accesslog.ActionEQ("therapy_order.created"), accesslog.EntityIDEQ(order.String())).OnlyX(ctx)
		p.check(entry.Metadata["kind"] == kind, "the log doesn't say what was ordered")
	}
}

func TestAnAssessorIsKeptOutOfTheRecord(t *testing.T) {
	p := newApp(t).treat()
	sit := p.technique("Tập ngồi")
	version := p.approved(sit)
	therapy := p.order("therapy")
	scorer, order := p.assessor("physical")

	record := []string{
		p.path("/examinations"), p.path("/roadmap"), p.path("/roadmap-versions"), p.path("/exercise-results"), p.path("/closure"),
		"/api/roadmap-versions/" + version.String(), "/api/patients/" + p.patient.ID.String(),
	}
	for _, url := range record {
		p.get(scorer, url).want(403)
	}
	p.check(p.logged("access.denied") == len(record), "a refusal wasn't logged")
	p.post(scorer, p.path("/proposals"), newChange(M{"action": "remove", "technique_id": sit})).want(403)
	p.get(scorer, "/api/patients").want(200).has("patients", 0)
	p.get(scorer, "/api/alerts").want(200).has("alerts", 0)

	p.get(scorer, "/api/therapy-orders").want(200).has("orders", 1).is("orders.0.id", order)
	p.get(p.doctor, "/api/therapy-orders").want(200).has("orders", 2)
	p.get(scorer, orderPath(therapy, "/handover")).want(403)
}

func TestATherapistWhoAlsoAssessesKeepsTheRecord(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	both, _ := p.assessor("speech")
	p.assign(both, "physical")
	p.get(both, p.path("/examinations")).want(200)
	p.get(both, p.path("/roadmap")).want(200)
	p.get(both, "/api/patients").want(200).has("patients", 1)
}

func TestAnAssessorNeverReadsTheTreatingTherapistsHandover(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	desk, old, next := p.person(deskMay...), p.therapist("physical"), p.therapist("physical")
	p.openSlot(old, 48*hours)
	p.openSlot(next, 48*hours)
	therapy := p.order("therapy")
	p.put(desk, orderPath(therapy, "/therapist"), M{"therapist_id": old.id}).want(200)
	p.put(old, orderPath(therapy, "/handover"), M{"handover_note": "Hay đau vai khi tập"}).want(204)
	p.post(desk, orderPath(therapy, "/therapist-changes"), M{"client_key": uuid.New(), "therapist_id": next.id, "reason": "Nghỉ phép"}).want(201)

	scorer, assessment := p.assessor("physical")
	p.get(next, orderPath(therapy, "/handover")).want(200).is("handover_note", "Hay đau vai khi tập")
	p.get(scorer, orderPath(assessment, "/handover")).want(200).is("handover_note", nil)
	p.put(scorer, orderPath(assessment, "/handover"), M{"handover_note": "Chưa chấm xong"}).want(204)
	p.get(next, orderPath(therapy, "/handover")).want(200).is("handover_note", "Hay đau vai khi tập")
}

func TestAnAssessorOpensOnlyTheirAssessmentSession(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	scorer, order := p.assessor("physical")
	slot := p.openSlotAt(scorer, p.clinic.Now().Truncate(time.Second))
	later := care.Slot{ShiftID: slot.ShiftID, AccountID: scorer.id, StartsAt: slot.EndsAt, EndsAt: slot.EndsAt.Add(hours)}
	assessment, training := p.session(order, slot), p.session(p.order("therapy"), later)

	day := care.DateOf(slot.StartsAt)
	url := "/api/therapy-sessions?from=" + day.Format(time.DateOnly) + "&to=" + day.AddDate(0, 0, 1).Format(time.DateOnly)
	p.get(scorer, url).want(200).has("sessions", 1).is("sessions.0.id", assessment)
	p.get(scorer, sessionPath(training, "/work")).want(403)
	p.put(scorer, sessionPath(training, "/check-in"), nil).want(403)

	p.put(scorer, sessionPath(assessment, "/check-in"), nil).want(200).is("session.status", "checked_in")
	p.get(scorer, sessionPath(assessment, "/work")).want(200).is("session.may_record", true).has("session.exercises", 0)
	p.put(scorer, sessionPath(assessment, "/record"), M{"results": []M{}, "note": "Ngồi vững"}).want(200).is("session.status", "recorded")
}

func TestAnAssessorOnShiftNeedsNoFreeSlot(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	desk, busy, offDuty := p.person(deskMay...), p.therapist("physical"), p.therapist("physical")
	// The only slot of the shift has begun, so nobody can book it.
	p.openSlotAt(busy, p.clinic.Now().Add(-time.Minute))
	assessment, therapy := p.order("assessment"), p.order("therapy")
	p.check(p.hears(p.doctor, "therapy_order.waiting") == 1, "only the therapy waits for a free slot")

	p.get(desk, orderPath(assessment, "/therapist-candidates")).want(200).has("candidates", 1).
		is("candidates.0.therapist.id", busy.id).is("candidates.0.is_working_now", true).has("candidates.0.next_slots", 0)
	p.get(desk, orderPath(therapy, "/therapist-candidates")).want(200).has("candidates", 0)
	p.put(desk, orderPath(therapy, "/therapist"), M{"therapist_id": busy.id}).refused("shift_not_confirmed")
	p.put(desk, orderPath(assessment, "/therapist"), M{"therapist_id": offDuty.id}).refused("shift_not_confirmed")
	p.put(desk, orderPath(assessment, "/therapist"), M{"therapist_id": busy.id}).want(200).is("order.therapist.id", busy.id)
}

func TestAnAssessorDoesNotTakeTheSkillsPlace(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	p.assessor("physical")
	treating, therapy := p.therapist("physical"), p.order("therapy")
	p.openSlot(treating, 48*hours)
	p.put(p.person(deskMay...), orderPath(therapy, "/therapist"), M{"therapist_id": treating.id}).want(200)
}

func TestAnAssessorCanReportThatThePatientIsUnwell(t *testing.T) {
	p := newApp(t).treat()
	scorer, _ := p.assessor("physical")
	p.post(scorer, p.path("/alerts"), M{"client_key": uuid.New(), "symptoms": []string{"pain"}}).want(201)
	p.check(p.hears(p.doctor, "alert.reported") == 1, "the doctor wasn't told")
}
