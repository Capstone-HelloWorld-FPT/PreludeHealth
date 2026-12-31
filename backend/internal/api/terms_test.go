package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func TestNewTermsAreAnnouncedAndAskedForOnTheirDay(t *testing.T) {
	a := newApp(t)
	admin, patient, nurse := a.person(rbac.ClinicSettingsManage), a.person(), a.person(deskMay...)
	in := func(days int) string { return a.clinic.Today().AddDate(0, 0, days).Format(time.DateOnly) }
	terms := func(days int) M {
		return M{"client_key": uuid.New(), "content": "The new text", "changes": "What changed", "effective_on": in(days)}
	}
	dueFor := func(who person) response { return a.get(who, "/api/terms/acceptance").want(200) }
	accept := func(who person, version int) response {
		return a.put(who, "/api/terms/acceptance", M{"version": version})
	}

	a.post(admin, "/api/terms", terms(15)).refused("setting_missing")
	a.set("terms_notice_days", "15")
	a.post(nurse, "/api/terms", terms(15)).want(403)
	a.post(admin, "/api/terms", terms(14)).want(422)
	body := terms(15)
	a.post(admin, "/api/terms", body).want(201).is("terms.version", 2.0).is("terms.state", "upcoming")
	a.post(admin, "/api/terms", body).want(201).is("terms.version", 2.0)
	a.check(a.logged("terms.published") == 1, "the version wasn't logged once")
	a.check(a.hears(patient, "terms.published") == 1, "the patient wasn't told once")
	a.check(a.hears(nurse, "terms.published") == 0, "staff were told")

	// Anybody reads every version, and until the day the old one stays in force.
	a.send("GET", "/api/terms", "", nil).want(200).has("versions", 2).
		is("versions.0.state", "upcoming").is("versions.1.state", "in_force").is("versions.1.version", 1.0)
	a.get(patient, "/api/clinic").want(200)
	dueFor(patient).is("terms", nil)
	accept(patient, 2).refused("terms_changed")

	// The version before can't come into force after the next one.
	a.post(admin, "/api/terms", terms(20)).want(201).is("terms.version", 3.0)
	a.post(admin, "/api/terms", terms(19)).want(422)

	a.ahead = care.StartOf(a.clinic.Today().AddDate(0, 0, 15)).Sub(time.Now()) + time.Minute
	a.get(patient, "/api/clinic").want(403).is("code", "terms_not_accepted")
	a.get(patient, "/api/profile/avatar").want(403).is("code", "terms_not_accepted")
	a.get(patient, "/api/auth/me").want(200)
	a.get(nurse, "/api/clinic").want(200)
	dueFor(nurse).is("terms", nil)
	dueFor(patient).is("terms.version", 2.0).is("terms.changes", "What changed")
	accept(patient, 1).refused("terms_changed")
	accept(patient, 2).want(204)
	a.check(a.logged("terms.accepted") == 1, "the acceptance wasn't logged")
	dueFor(patient).is("terms", nil)
	a.get(patient, "/api/clinic").want(200)

	// Somebody from before the terms were asked for has never accepted any.
	old := a.person()
	a.db.Account.UpdateOneID(old.id).ClearTermsVersion().ExecX(ctx)
	a.get(old, "/api/clinic").want(403).is("code", "terms_not_accepted")
}
