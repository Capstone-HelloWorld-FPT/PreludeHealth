package api_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/practicereport"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/features/staffing"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func practice(from string) M {
	return M{
		"employment": "permanent", "license_no": "=1+1", "scope": "Phục hồi chức năng", "practising_since": nil,
		"license_expires_on": nil, "other_workplace": nil,
		"hours": []M{{"place": "clinic", "weekday": 1, "starts_at": from, "ends_at": "11:00"}},
	}
}

func TestNobodyGetsWorkBeforeTheirRegistrationIsCompleted(t *testing.T) {
	p := newApp(t).treat()
	manager := p.person(rbac.ClinicShiftsManage)
	p.set("slot_minutes", "30")
	p.set("slot_capacity", "1")
	shift := func(who person, in int) M {
		from := care.StartOf(p.clinic.Today().AddDate(0, 0, in)).Add(8 * hours)
		return M{"client_key": uuid.New(), "staff_id": who.id, "starts_at": from, "ends_at": from.Add(2 * hours)}
	}
	p.post(manager, "/api/shifts", shift(p.doctor, 5)).want(201)
	p.noError(p.clinic.RequireRoom(ctx, p.db, p.doctor.id))

	// The licence runs out in between: today still counts, next week doesn't.
	p.db.PracticeRegistration.Delete().ExecX(ctx)
	p.db.PracticeRegistration.Create().SetAccountID(p.doctor.id).SetVersionNo(1).SetEmployment(practiceregistration.EmploymentPermanent).
		SetLicenseNo("1").SetScope("1").SetHours([]schema.PracticeHours{}).SetCreatedBy(p.doctor.id).
		SetLicenseExpiresOn(p.clinic.Today().AddDate(0, 0, 3)).SetCompletedOn(p.clinic.Today()).ExecX(ctx)
	p.post(manager, "/api/shifts", shift(p.doctor, 3)).want(201)
	p.post(manager, "/api/shifts", shift(p.doctor, 4)).refused("not_registered")

	p.db.PracticeRegistration.Update().ClearCompletedOn().ExecX(ctx)
	p.post(manager, "/api/shifts", shift(p.doctor, 2)).refused("not_registered")
	p.check(p.clinic.RequireRoom(ctx, p.db, p.doctor.id) != nil, "an unregistered doctor got a patient")
}

func TestAnUnfinishedNewVersionTakesNoWorkAway(t *testing.T) {
	a := newApp(t)
	admin, doctor := a.person(rbac.AccountsRolesManage), a.doctor()
	a.noError(a.clinic.RequireRoom(ctx, a.db, doctor.id))
	a.put(admin, "/api/accounts/"+itoa(doctor.id)+"/practice-registration", practice("08:00")).want(200).
		is("practice_registrations.0.completed_on", nil)
	a.noError(a.clinic.RequireRoom(ctx, a.db, doctor.id))
}

func TestTheHealthAuthorityHasToBeTold(t *testing.T) {
	a := newApp(t)
	admin, therapist := a.person(rbac.AccountsRolesManage, rbac.AccountsUpdate), a.therapist(therapistskill.SkillSpeech)
	a.db.PracticeRegistration.Delete().ExecX(ctx)
	path := "/api/accounts/" + itoa(therapist.id) + "/practice-registration"
	open := func(count int) response {
		return a.get(admin, "/api/practice-reports").want(200).has("practice_reports", count)
	}
	a.get(therapist, "/api/practice-reports").want(403)

	// Completing the first version closes its report.
	a.put(admin, path, practice("08:00")).want(200)
	open(1).is("practice_reports.0.kind", "joined").is("practice_reports.0.due_on", a.dayIn(10))
	a.put(admin, path+"/completion", M{"version_no": 1, "completed_on": a.dayIn(0)}).want(200)
	open(0)

	// New hours have no deadline until the clinic sets one; a change of the scope brings the law's.
	a.put(admin, path, practice("09:00")).want(200)
	open(1).is("practice_reports.0.kind", "changed").is("practice_reports.0.due_on", nil)
	a.set("hours_change_report_days", "20")
	a.put(admin, path, practice("10:00")).want(200)
	open(1).is("practice_reports.0.due_on", a.dayIn(20))
	wider := practice("10:00")
	wider["scope"] = "Ngôn ngữ trị liệu"
	a.put(admin, path, wider).want(200)
	changed := open(1).is("practice_reports.0.due_on", a.dayIn(10)).id("practice_reports.0.id")
	sent := "/api/practice-reports/" + changed.String()
	a.send("PUT", sent, therapist.token, M{"reported_on": a.dayIn(0)}).want(403)
	a.send("PUT", sent, admin.token, M{"reported_on": a.dayIn(1)}).want(422)
	a.put(admin, sent, M{"reported_on": a.dayIn(0)}).want(204)
	open(0)

	// Undoing a lock at once leaves nothing to tell. Coming back after the authority was told does.
	lock := "/api/accounts/" + itoa(therapist.id) + "/work-lock"
	a.send("PUT", lock, admin.token, nil).want(204)
	a.send("PUT", lock, admin.token, nil).want(204)
	open(1).is("practice_reports.0.kind", "left").is("practice_reports.0.due_on", a.dayIn(3))
	a.delete(admin, lock).want(204)
	open(0)
	a.send("PUT", lock, admin.token, nil).want(204)
	a.put(admin, "/api/practice-reports/"+open(1).id("practice_reports.0.id").String(), M{"reported_on": a.dayIn(0)}).want(204)
	a.delete(admin, lock).want(204)
	open(1).is("practice_reports.0.kind", "joined")
	a.send("PUT", "/api/accounts/"+itoa(therapist.id)+"/clinic-role", admin.token,
		M{"max_patients": nil, "practising_since": nil, "license_expires_on": nil, "skills": []string{}}).want(200)
	open(2).is("practice_reports.0.kind", "left")
}

func TestEachReportDeadlineIsRemindedOnceBeforeAndOnceAfter(t *testing.T) {
	a := newApp(t)
	admin, doctor := a.person(rbac.AccountsRolesManage), a.doctor()
	owe := func(in int) {
		due := a.clinic.Today().AddDate(0, 0, in)
		a.db.PracticeReport.Create().SetAccountID(doctor.id).SetKind(practicereport.KindJoined).SetDueOn(due).ExecX(ctx)
	}
	remind := func(want int) {
		t.Helper()
		feature := &staffing.Feature{Clinic: a.clinic}
		a.noError(feature.RemindPracticeReports(ctx))
		a.noError(feature.RemindPracticeReports(ctx))
		if got := a.hears(admin, "practice_report.deadline"); got != want {
			t.Fatalf("%d reminders, want %d", got, want)
		}
	}
	a.db.PracticeReport.Create().SetAccountID(doctor.id).SetKind(practicereport.KindChanged).ExecX(ctx)
	owe(9)
	remind(0)
	owe(1)
	remind(1)
	a.db.PracticeReport.Update().Where(practicereport.RemindersSentEQ(1)).SetDueOn(a.clinic.Today().AddDate(0, 0, -1)).ExecX(ctx)
	remind(2)
	// Seen for the first time when it is already late: one reminder, not two.
	owe(-1)
	remind(3)
}

func TestTheStaffListIsASafeSpreadsheet(t *testing.T) {
	a := newApp(t)
	admin, doctor, unregistered := a.person(rbac.AccountsRolesManage), a.doctor(), a.therapist(therapistskill.SkillSpeech)
	a.db.PracticeRegistration.Delete().ExecX(ctx)
	a.put(admin, "/api/accounts/"+itoa(doctor.id)+"/practice-registration", practice("08:00")).want(200)
	a.get(unregistered, "/api/practice-registrations/export").want(403)
	file := a.get(admin, "/api/practice-registrations/export").want(200)
	lines := strings.Split(strings.TrimSpace(file.Body.String()), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "\ufeffHọ tên,") {
		t.Fatalf("got %q", lines)
	}
	if !strings.Contains(lines[1], ",Bác sĩ,Cơ hữu,'=1+1,") || !strings.Contains(lines[1], "Thứ Hai 08:00-11:00") {
		t.Errorf("got %q", lines[1])
	}
	if got := file.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("content type %q", got)
	}
}
