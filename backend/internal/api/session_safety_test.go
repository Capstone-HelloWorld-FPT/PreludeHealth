package api_test

import (
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/internal/features/bookings"
	"preludehealth/backend/internal/platform/rbac"
)

// atSession is a patient with one session booked for now, with a therapist who may record it.
type atSession struct {
	*treated
	desk, therapist person
	session         uuid.UUID
	path            string
}

func newAtSession(t *testing.T) *atSession {
	t.Helper()
	a := newClinicApp(t)
	p, desk := a.treat(), a.person(deskMay...)
	p.inTraining(everyDay(a.useExercises()["34"]))
	therapist := a.therapist("physical")
	a.allow(therapist, rbac.TherapySessionsRecord)
	for key, value := range map[string]string{
		"training_systolic_min": "90", "training_systolic_max": "160", "training_diastolic_max": "100",
		"training_pulse_min": "50", "training_pulse_max": "110",
	} {
		a.set(key, value)
	}
	order := p.order("therapy")
	// Assigning needs a free slot still to come; the session itself is now.
	a.openSlot(therapist, 48*hours)
	slot := a.openSlot(therapist, 0)
	a.put(desk, orderPath(order, "/therapist"), M{"therapist_id": therapist.id}).want(200)
	session := p.session(order, slot)
	return &atSession{treated: p, desk: desk, therapist: therapist, session: session, path: "/api/therapy-sessions/" + session.String()}
}

func TestASessionNobodyCheckedInIsMissed(t *testing.T) {
	s := newAtSession(t)
	feature := &bookings.Feature{Clinic: s.clinic}
	s.noError(feature.MarkMissed(ctx))
	s.check(s.db.TherapySession.GetX(ctx, s.session).Status == therapysession.StatusBooked, "missed before it ended")
	s.ahead += 24 * hours
	s.noError(feature.MarkMissed(ctx))
	s.noError(feature.MarkMissed(ctx))
	s.check(s.db.TherapySession.GetX(ctx, s.session).Status == therapysession.StatusMissed, "not missed")
	s.check(s.openCalls(calltask.KindRebook) == 1, "the reception has nobody to phone")
	s.check(s.logged("therapy_session.missed") == 1, "not logged once")
}

func TestAnotherTherapistLeadsASessionOnce(t *testing.T) {
	s := newAtSession(t)
	substitute := s.app.therapist("physical")
	s.allow(substitute, rbac.TherapySessionsRecord)
	cover := M{"therapist_id": substitute.id}
	s.put(s.therapist, s.path+"/covering-therapist", cover).want(403)
	s.put(s.desk, s.path+"/covering-therapist", M{"therapist_id": s.therapist.id}).want(422)
	s.put(s.desk, s.path+"/covering-therapist", cover).want(422)
	s.openSlot(substitute, 0)
	s.put(s.desk, s.path+"/covering-therapist", cover).want(200)
	s.get(substitute, s.path+"/work").want(403)
	s.put(s.desk, s.path+"/check-in", nil).want(200)
	s.get(substitute, s.path+"/work").want(200).is("session.may_record", true)
	s.get(s.therapist, s.path+"/work").want(200).is("session.may_record", false)
}

func TestACorrectedRecordKeepsTheOldVersion(t *testing.T) {
	s := newAtSession(t)
	s.put(s.desk, s.path+"/check-in", nil).want(200)
	item := s.get(s.therapist, s.path+"/work").want(200).id("session.exercises.0.id")
	s.put(s.therapist, s.path+"/record", M{
		"systolic": 125, "diastolic": 80, "pulse": 75, "results": []M{{"item_id": item, "result": "done"}},
	}).want(200).is("session.record_version", 1)

	correction := M{
		"version": 1, "reason": "Ghi nhầm", "systolic": 130, "diastolic": 80, "pulse": 75,
		"results": []M{{"item_id": item, "result": "partial", "reason": "Mệt"}},
	}
	s.post(s.desk, s.path+"/record-versions", correction).want(403)
	s.post(s.therapist, s.path+"/record-versions", correction).want(201).is("session.record_version", 2).
		is("session.results.0.result", "partial").is("session.systolic", 130)
	s.post(s.therapist, s.path+"/record-versions", correction).refused("record_changed")
	s.get(s.therapist, s.path+"/record-versions").want(200).has("versions", 1).
		is("versions.0.systolic", 125).is("versions.0.results.0.result", "done").is("versions.0.reason", "Ghi nhầm")
}

func TestHighBloodPressureStopsTheSessionAndTellsTheDoctor(t *testing.T) {
	s := newAtSession(t)
	s.put(s.desk, s.path+"/check-in", nil).want(200)
	item := s.get(s.therapist, s.path+"/work").want(200).id("session.exercises.0.id")
	s.put(s.therapist, s.path+"/record", M{
		"systolic": 190, "diastolic": 80, "pulse": 75,
		"results": []M{{"item_id": item, "result": "not_done", "reason": "Huyết áp cao"}},
	}).want(200).is("session.status", "not_done")
	s.check(s.hears(s.doctor, "session.vitals_out_of_range") == 1, "the doctor wasn't told")
	s.post(s.therapist, s.path+"/record-versions", M{
		"version": 1, "reason": "Sửa", "systolic": 190, "diastolic": 80, "pulse": 75,
		"results": []M{{"item_id": item, "result": "done"}},
	}).refused("vitals_out_of_range")
}
