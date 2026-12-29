package api_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/internal/features/databreaches"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/settings"
)

func TestEachSettingIsChangedOnlyByItsOwner(t *testing.T) {
	a := newApp(t)
	head, admin := a.person(headMay...), a.person(adminMay...)
	change := M{"value": 4, "reason": "Chốt"}
	a.put(head, "/api/settings/missed_sessions_limit", change).want(200)
	a.put(admin, "/api/settings/login_failures_max", change).want(200)
	a.put(admin, "/api/settings/missed_sessions_limit", change).want(403)
	a.put(head, "/api/settings/login_failures_max", change).want(403)
	a.put(head, "/api/settings/no_such_number", change).want(404)
	for _, who := range []person{a.person(doctorMay...), a.person()} {
		a.get(who, "/api/settings").want(403)
		a.put(who, "/api/settings/no_such_number", change).want(403)
	}
	a.get(admin, "/api/settings").want(200).has("settings", len(settings.All))
}

func TestASettingRefusesAValueThatMakesNoSense(t *testing.T) {
	a := newApp(t)
	head := a.person(headMay...)
	for _, bad := range []struct {
		key   string
		value any
	}{
		{"missed_sessions_limit", 0}, {"missed_sessions_limit", -3}, {"missed_sessions_limit", 2.5}, {"missed_sessions_limit", "3"},
		{"missed_sessions_limit", nil}, {"missed_sessions_limit", 10_001}, {"barthel_worsening_points", 12},
		{"barthel_worsening_points", 105}, {"adherence_percent_min", 101}, {"caution_exercises_at_home", 1}, {"therapist_assigned_by", "anybody"},
	} {
		a.put(head, "/api/settings/"+bad.key, M{"value": bad.value, "reason": "Thử"}).want(422)
	}
	a.put(head, "/api/settings/barthel_worsening_points", M{"value": 100}).want(200)
}

func TestEachChangeOfASettingIsANewVersionWithAReason(t *testing.T) {
	a := newApp(t)
	head, url := a.person(headMay...), "/api/settings/missed_sessions_limit"
	a.put(head, url, M{"value": 3}).want(200)
	a.put(head, url, M{"value": 5}).want(422)
	a.put(head, url, M{"value": 5, "reason": "  "}).want(422)
	a.put(head, url, M{"value": 5, "reason": "Vắng nhiều quá"}).want(200).
		is("setting.value", 5).is("setting.version_no", 2).is("setting.changed_by.id", head.id)
	a.check(a.db.ClinicSetting.Query().CountX(ctx) == 2 && a.logged("setting.changed") == 2, "the versions don't match the log")
	// A default is already in force, so replacing it is a change.
	a.put(head, "/api/settings/therapist_assigned_by", M{"value": "main_doctor"}).want(422)

	a.breakLog()
	a.put(head, url, M{"value": 6, "reason": "Thử"}).want(500)
	a.check(a.db.ClinicSetting.Query().CountX(ctx) == 2, "a change stayed without its log entry")
}

func TestSignInLocksAfterTheNumberTheClinicChose(t *testing.T) {
	a := newApp(t)
	a.signUp("an@example.test")
	a.set("login_failures_max", "2")
	signIn := func(password string) response {
		return a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": password})
	}
	signIn("wrong").want(401)
	signIn("wrong").want(401)
	signIn(password).want(401)
}

func TestPeopleSeeOnlyTheirOwnNotifications(t *testing.T) {
	a := newApp(t)
	me, other := a.person(), a.person()
	for _, title := range []string{"1", "2", "3"} {
		a.noError(a.clinic.Tell(ctx, a.db, care.Notice{Type: "roadmap.approved", Title: title}, me.id))
	}
	a.noError(a.clinic.Tell(ctx, a.db, care.Notice{Type: "roadmap.approved", Title: "Của người khác"}, other.id))

	page := a.get(me, "/api/me/notifications?limit=2").want(200).has("notifications", 2).is("unread_count", 3).is("notifications.0.title", "3")
	a.get(me, "/api/me/notifications?limit=2&cursor="+page.get("next_cursor").(string)).want(200).
		has("notifications", 1).is("notifications.0.title", "1").is("next_cursor", nil)

	read := "/api/me/notifications/" + page.get("notifications.0.id").(string) + "/read"
	a.put(other, read, nil).want(404)
	a.put(me, read, nil).want(204)
	first := a.get(me, "/api/me/notifications").want(200).is("unread_count", 2)
	// Reading it again keeps when it was first read.
	a.ahead = time.Minute
	a.put(me, read, nil).want(204)
	a.check(a.get(me, "/api/me/notifications").Body.String() == first.Body.String(), "reading it again changed it")
}

func (a *app) newBreach(isAttack bool) M {
	return M{
		"client_key": uuid.New(), "detected_at": a.clinic.Now(), "is_attack": isAttack,
		"data_kinds": "Tên, số điện thoại", "affected_count": 12, "consequences": nil, "actions_taken": "Đã khóa tài khoản",
	}
}

func TestStaffReportALeakAndWhoeverFollowsItUpHears(t *testing.T) {
	a := newApp(t)
	admin, head, desk := a.person(adminMay...), a.person(headMay...), a.person(deskMay...)
	body := a.newBreach(false)
	first := a.post(desk, "/api/data-breaches", body).want(201).is("breach.reported_by.id", desk.id).is("breach.attack_due_at", nil)
	a.post(desk, "/api/data-breaches", body).want(201).is("breach.id", first.get("breach.id"))
	a.check(a.hears(admin, "data_breach.reported") == 1 && a.hears(head, "data_breach.reported") == 1, "not everybody heard once")
	a.post(a.person(), "/api/data-breaches", a.newBreach(true)).want(403)
	a.get(desk, "/api/data-breaches").want(403)
	a.get(admin, "/api/data-breaches").want(200).has("breaches", 1)

	url := "/api/data-breaches/" + first.get("breach.id").(string)
	a.patch(admin, url, M{"breach_level": "Cao"}).want(403)
	a.patch(head, url, M{"breach_level": "Cao"}).want(200).is("breach.breach_level", "Cao").is("breach.actions_taken", "Đã khóa tài khoản")

	a.breakLog()
	a.post(admin, "/api/data-breaches", a.newBreach(false)).want(500)
	a.check(a.db.DataBreach.Query().CountX(ctx) == 1, "a leak stayed without its log entry")
}

func TestTheDeadlinesOfALeakNeverSkipDays(t *testing.T) {
	a := newApp(t)
	admin := a.person(adminMay...)
	id := a.post(admin, "/api/data-breaches", a.newBreach(true)).want(201).get("breach.id").(string)
	wantReminders := func(after time.Duration, count int) {
		t.Helper()
		a.ahead = after
		for range 2 {
			a.noError((&databreaches.Feature{Clinic: a.clinic}).Remind(ctx))
		}
		if got := a.hears(admin, "data_breach.deadline"); got != count {
			t.Fatalf("after %s: %d reminders, want %d", after, got, count)
		}
	}
	wantReminders(0, 0)
	wantReminders(13*hours, 1)
	wantReminders(25*hours, 2)
	a.patch(admin, "/api/data-breaches/"+id, M{"attack_reported_at": a.clinic.Now()}).want(200)
	wantReminders(37*hours, 3)
	a.patch(admin, "/api/data-breaches/"+id, M{"authority_notified_at": a.clinic.Now(), "patients_notified_at": a.clinic.Now()}).want(200)
	wantReminders(200*hours, 3)
}

func TestTreatingAPatientNeedsThePermissionToo(t *testing.T) {
	p := newApp(t).treat()
	p.set("follow_up_tolerance_days", "3")
	sit := p.technique("Tập ngồi")
	draft, booking := p.draft(sit), p.newVisit(at(p.openSlot(p.doctor, 48*hours)))
	physio := p.therapist("physical")
	p.assign(physio, "physical")
	p.takeAwayPermissions(p.doctor)
	p.takeAwayPermissions(physio)

	p.get(p.doctor, p.path("/roadmap")).want(403)
	p.get(p.doctor, p.path("/roadmap-versions")).want(403)
	p.approve(draft).want(403)
	p.post(p.doctor, p.path("/therapy-orders"), newOrder("therapy")).want(403)
	p.post(p.doctor, "/api/visits", booking).want(403)
	for _, list := range []string{"proposals", "therapy-orders", "assignment-requests", "visits?from=2026-01-01&to=2026-01-31"} {
		p.get(p.doctor, "/api/"+list).want(403)
	}
	p.get(physio, p.path("/roadmap")).want(403)
	p.post(physio, p.path("/proposals"), newChange(M{"action": "remove", "technique_id": sit})).want(403)
	p.check(p.logged("access.denied") == 11, "not every refusal was logged")
}

func TestThePermissionAloneOpensNobodyElsesPatient(t *testing.T) {
	p := treatWithNumbers(t)
	version := p.approved(p.technique("Tập ngồi"))
	visit := p.book(p.openSlot(p.doctor, 48*hours))
	p.order("therapy")
	stranger := p.app.doctor()
	p.get(stranger, p.path("/roadmap")).want(403)
	p.post(stranger, p.path("/therapy-orders"), newOrder("therapy")).want(403)
	p.post(stranger, "/api/visits", p.newVisit(at(p.openSlot(p.doctor, 49*hours)))).want(403)
	p.get(stranger, visitPath(visit, "")).want(403)
	p.consent(stranger, version, byCode(p, "agreed")).want(403)
	p.get(stranger, "/api/therapy-orders").want(200).has("orders", 0)
	p.get(p.doctor, "/api/therapy-orders").want(200).has("orders", 1)
}

func TestASuperAdminOpensEveryPatientAndEachViewIsLogged(t *testing.T) {
	p := newApp(t).treat()
	version := p.approved(p.technique("Tập ngồi"))
	id, token := p.signUp(superAdmin)
	root := person{id, token}
	p.get(root, p.path("/roadmap")).want(200)
	p.get(root, "/api/roadmap-versions/"+version.String()).want(200)
	defer func() {
		p.get(root, "/api/therapy-orders").want(200)
		p.get(root, "/api/assignment-requests").want(200)
		p.check(p.logged("record.viewed") == 4, "the lists weren't logged")
	}()
	entry := p.db.AccessLog.Query().Where(accesslog.ActionEQ("record.viewed")).Order(ent.Desc(accesslog.FieldID)).FirstX(ctx)
	p.check(p.logged("record.viewed") == 2 && *entry.ActorRole == "super_admin" && *entry.PatientID == p.patient.ID, "the views weren't logged")
}

func TestAPartThatIsNotBuiltYetSaysSo(t *testing.T) {
	p := newApp(t).treat()
	draft := p.draft(p.technique("Tập ngồi"))
	p.clinic.Ports = care.Unconnected()
	p.approve(draft).want(503)
}

func TestGuessesSentTogetherAllCount(t *testing.T) {
	a := newApp(t)
	id, _ := a.signUp("an@example.test")
	a.set("login_failures_max", "4")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": "wrong"}) })
	}
	wg.Wait()
	a.check(a.db.Account.GetX(ctx, id).LockedUntil != nil, "the account isn't locked")
}
