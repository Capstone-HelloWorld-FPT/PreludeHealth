package api_test

import (
	"testing"
	"time"

	"preludehealth/backend/ent/account"
	"preludehealth/backend/internal/features/staffing"
)

func TestNewsOfADeathStopsBookingsAndCanBeTakenBack(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	p.inTraining(everyDay(a.useExercises()["34"]))
	path := "/api/patients/" + p.patient.ID.String() + "/death-report"
	news := M{"informant": "Con gái", "informed_at": a.clinic.Now().Add(-time.Hour)}

	p.put(p.account, path, news).want(403)
	p.put(a.person(deskMay...), path, news).want(204)
	p.get(p.account, "/api/me/exercises").want(200).is("state", "paused")
	if got := a.toldOfIncidents(p.doctor, "patient.reported_dead"); got != 1 {
		t.Fatalf("the doctor was told %d times", got)
	}
	p.delete(a.person(deskMay...), path).want(403)
	p.delete(p.doctor, path).want(204)
	p.get(p.account, "/api/me/exercises").want(200).is("state", "active")

	p.put(p.doctor, path, news).want(204)
	p.send("PUT", p.path("/closure"), p.doctor.token, M{"reason": "deceased", "summary": "Đã mất tại nhà"}).want(200).is("closure.status", "closed")
	p.get(p.account, "/api/me/exercises").want(401)
	p.delete(p.doctor, path).want(204)
	// The account works again; the sessions that were ended stay ended.
	if status := a.db.Account.GetX(t.Context(), p.account.id).Status; status != account.StatusActive {
		t.Fatalf("the account is %s", status)
	}
}

func TestTheDoctorIsAskedOnceAboutALongHospitalStay(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	ctx := t.Context()
	a.clinic.DB.TreatmentEpisode.UpdateOneID(p.episode).SetHospitalizedAt(a.clinic.Now().AddDate(0, 0, -31)).ExecX(ctx)
	job := (&staffing.Feature{Clinic: a.clinic}).RemindLongStays
	for range 2 {
		if err := job(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.toldOfIncidents(p.doctor, "episode.long_hospital_stay"); got != 1 {
		t.Fatalf("the doctor was told %d times", got)
	}
}
