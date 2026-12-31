package api_test

import (
	"testing"

	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/rbac"
)

func TestAPractisingRegistrationKeepsItsVersions(t *testing.T) {
	a := newApp(t)
	admin, doctor := a.person(rbac.AccountsRolesManage), a.doctor()
	a.db.PracticeRegistration.Delete().ExecX(ctx)
	path := "/api/accounts/" + itoa(doctor.id) + "/practice-registration"
	hours := func(from, to string) []M {
		return []M{
			{"place": "clinic", "weekday": 1, "starts_at": from, "ends_at": to},
			{"place": "elsewhere", "weekday": 1, "starts_at": "07:00", "ends_at": "11:00"},
		}
	}
	body := M{
		"employment": "collaborator", "license_no": " 001/HN-CCHN ", "scope": "Phục hồi chức năng", "practising_since": "2015-01-31",
		"license_expires_on": "2040-01-31", "other_workplace": "Bệnh viện B", "hours": hours("13:00", "17:00"),
	}
	a.send("GET", path, doctor.token, nil).want(403)
	a.send("PUT", path, doctor.token, body).want(403)
	a.get(admin, path).want(200).has("practice_registrations", 0)
	a.put(admin, path, body).want(200).has("practice_registrations", 1).
		is("practice_registrations.0.license_no", "001/HN-CCHN").is("practice_registrations.0.completed_on", nil)

	done := func(version int, day string) M { return M{"version_no": version, "completed_on": day} }
	a.send("PUT", path+"/completion", admin.token, done(1, a.dayIn(1))).want(422)
	a.put(admin, path+"/completion", done(1, a.dayIn(0))).want(200).is("practice_registrations.0.completed_on", a.dayIn(0))

	body["hours"] = hours("10:00", "17:00")
	a.send("PUT", path, admin.token, body).want(422)
	// New hours are a version that isn't completed yet, and the old one stays as it was.
	body["hours"], body["license_expires_on"] = hours("14:00", "17:00"), nil
	a.put(admin, path, body).want(200).has("practice_registrations", 2).
		is("practice_registrations.0.version_no", 2).is("practice_registrations.0.completed_on", nil).
		is("practice_registrations.1.hours.1.starts_at", "13:00").is("practice_registrations.1.completed_on", a.dayIn(0))
	a.send("PUT", path+"/completion", admin.token, done(1, a.dayIn(0))).refused("registration_changed")

	// The licence reaches the doctor, whom delegations read, and the clinic role no longer changes it.
	role := "/api/accounts/" + itoa(doctor.id) + "/clinic-role"
	a.get(admin, role).want(200).is("practising_since", "2015-01-31").is("license_expires_on", nil)
	a.put(admin, role, M{"max_patients": 5, "practising_since": nil, "license_expires_on": "2030-01-01", "skills": []string{}}).want(200).
		is("max_patients", 5).is("practising_since", "2015-01-31").is("license_expires_on", nil)
}

func TestOnlyDoctorsAndTherapistsHaveAPractisingRegistration(t *testing.T) {
	a := newApp(t)
	admin, patient, therapist := a.person(rbac.AccountsRolesManage), a.person(), a.therapist(therapistskill.SkillSpeech)
	a.db.PracticeRegistration.Delete().ExecX(ctx)
	path := func(who person) string { return "/api/accounts/" + itoa(who.id) + "/practice-registration" }
	body := M{
		"employment": "permanent", "license_no": "1", "scope": "Ngôn ngữ trị liệu", "practising_since": nil, "license_expires_on": nil,
		"other_workplace": nil, "hours": []M{{"place": "clinic", "weekday": 7, "starts_at": "07:00", "ends_at": "11:00"}},
	}
	a.send("PUT", path(patient), admin.token, body).refused("not_a_clinician")
	a.put(admin, path(therapist), body).want(200).has("practice_registrations", 1)
	body["practising_since"] = a.dayIn(1)
	a.send("PUT", path(therapist), admin.token, body).want(422)
}
