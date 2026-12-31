package api_test

import (
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/internal/features/caregivers"
	"preludehealth/backend/internal/platform/care"
)

// newSharing is a patient in training who agreed to share, with a relative who has no rights of their own.
func newSharing(t *testing.T) (*treated, person) {
	t.Helper()
	a := newClinicApp(t)
	a.clinic.Caregivers = caregivers.Links{Clinic: a.clinic}
	p := a.treat()
	p.inTraining(everyDay(a.useExercises()["34"]))
	a.fakes.Purposes = map[uuid.UUID][]care.Purpose{p.patient.ID: {care.SharingPurpose}}
	return p, a.person()
}

// linkRelative uses a new code, and has the patient approve the groups.
func (t *treated) linkRelative(relative person, groups ...string) uuid.UUID {
	t.Helper()
	code := t.post(t.account, "/api/me/caregiver-invitations", nil).want(201).get("code").(string)
	t.post(relative, "/api/me/caregiver-invitations/redeem", M{"code": code}).want(201)
	link := t.get(t.account, "/api/me/caregivers").want(200).id("links.0.id")
	t.put(t.account, "/api/me/caregivers/"+link.String(), M{"groups": groups}).want(200).is("link.status", "active")
	return link
}

func TestARelativeSeesOnlyWhatThePatientOpened(t *testing.T) {
	p, relative := newSharing(t)
	exercises := "/api/patients/" + p.patient.ID.String() + "/exercises"
	appointments := "/api/me/appointments?patient_id=" + p.patient.ID.String()

	code := p.post(p.account, "/api/me/caregiver-invitations", nil).want(201).get("code").(string)
	p.post(relative, "/api/me/caregiver-invitations/redeem", M{"code": "WRONG"}).refused("code_unusable")
	p.post(relative, "/api/me/caregiver-invitations/redeem", M{"code": code}).want(201)
	p.post(p.person(), "/api/me/caregiver-invitations/redeem", M{"code": code}).refused("code_unusable")
	p.get(relative, appointments).want(403)

	link := p.get(p.account, "/api/me/caregivers").want(200).has("links", 1).is("links.0.status", "pending").id("links.0.id")
	path := "/api/me/caregivers/" + link.String()
	p.put(relative, path, M{"groups": []string{"record"}}).want(403)
	p.put(p.account, path, M{"groups": []string{}}).want(200)
	p.get(relative, appointments).want(200)
	p.get(relative, exercises).want(403)

	p.put(p.account, path, M{"groups": []string{"roadmap"}}).want(200).has("link.groups", 2)
	mine := p.get(relative, exercises).want(200).has("exercises", 1)
	p.post(relative, exercises+"/"+mine.id("exercises.0.id").String()+"/results", M{"client_key": uuid.New(), "result": "done"}).
		want(201).is("exercises.0.done_today", 1)

	// A change works from the next request.
	p.put(p.account, path, M{"groups": []string{}}).want(200)
	p.get(relative, exercises).want(403)
	p.delete(relative, path).want(204)
	p.get(relative, appointments).want(403)
}

func TestNothingIsSharedWithoutTheConsent(t *testing.T) {
	p, relative := newSharing(t)
	link := p.linkRelative(relative, "roadmap")
	exercises := "/api/patients/" + p.patient.ID.String() + "/exercises"
	p.get(relative, exercises).want(200)
	p.fakes.Purposes = nil
	p.get(relative, exercises).want(403)
	p.post(p.account, "/api/me/caregiver-invitations", nil).refused("sharing_not_agreed")
	p.delete(p.account, "/api/me/caregivers/"+link.String()).want(204)
}

func TestThePatientSeesWhoUsedTheirData(t *testing.T) {
	p, relative := newSharing(t)
	p.linkRelative(relative, "progress", "record")
	p.get(relative, "/api/patients/"+p.patient.ID.String()+"/record").want(200).has("episodes", 1)
	p.get(p.account, "/api/patients/"+p.patient.ID.String()+"/record").want(200).has("episodes", 1)
	p.get(p.person(), "/api/patients/"+p.patient.ID.String()+"/record").want(403)
	p.get(relative, p.path("/exercise-results")).want(200)
	log := p.get(p.account, "/api/me/access-log").want(200)
	entries := log.get("entries").([]any)
	for _, entry := range entries {
		if e := entry.(map[string]any); e["role"] == "caregiver" && e["action"] == "record.viewed" {
			p.get(p.doctor, "/api/me/access-log").want(404)
			return
		}
	}
	t.Fatalf("the relative's view isn't listed: %s", log.Body)
}
