package api_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/features/accounts"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/features/shifts"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/ratelimit"
)

// invitingBy serves the accounts slice on its own, with an inbox for its emails. Everything else still goes to the app.
func invitingBy(a *app) (*inbox, func()) {
	mail := &inbox{}
	tokens := &authn.TokenIssuer{Secret: strings.Repeat("s", 32), AccessTTL: time.Minute}
	mux, whole := http.NewServeMux(), a.handler
	humaAPI := humago.New(mux, huma.DefaultConfig("Test", "1"))
	grp := huma.NewGroup(humaAPI, "/api")
	grp.UseMiddleware((&authn.Authenticator{
		DB: a.db, Tokens: tokens, OwesTerms: func(context.Context, *ent.Account) (bool, error) { return false, nil },
	}).Middleware(humaAPI))
	feature := &accounts.Feature{
		DB: a.db, Checker: a.clinic.Checker, Clinic: a.clinic, Passwords: &auth.PasswordLinks{
			DB: a.db, Limiter: ratelimit.New(), Mailer: mail.mailer(), WebURL: "https://web.example.test/",
		},
	}
	feature.Register(grp)
	a.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/accounts") && !strings.HasSuffix(r.URL.Path, "/clinic-role") {
			mux.ServeHTTP(w, r)
			return
		}
		whole.ServeHTTP(w, r)
	})
	return mail, func() { feature.Passwords.Limiter = ratelimit.New() }
}

var activationLink = regexp.MustCompile(`https://web\.example\.test/activate#(\S+)`)

func (b *inbox) lastToken() string {
	return activationLink.FindStringSubmatch(b.sent[len(b.sent)-1].Text)[1]
}

func TestANewStaffMemberSetsTheirPasswordThroughTheNewestLinkOnce(t *testing.T) {
	a := newApp(t)
	mail, forgetLimits := invitingBy(a)
	admin := a.with("accounts.update", "accounts.view")
	body := M{"first_name": " Binh ", "last_name": "Tran", "email": "Binh@Example.test"}
	a.send("POST", "/api/accounts", a.with("accounts.view"), body).want(403)

	mail.status = http.StatusInternalServerError
	a.send("POST", "/api/accounts", admin, body).want(502)
	mail.status = 0
	// The failed email left no account behind.
	made := a.send("POST", "/api/accounts", admin, body).want(201)
	if made.get("account.full_name") != "Binh Tran" || made.get("account.is_awaiting_activation") != true {
		t.Fatalf("got %s", made.Body)
	}
	a.send("POST", "/api/accounts", admin, body).want(422)
	first := mail.lastToken()

	resend := fmt.Sprintf("/api/accounts/%v/password-links", made.get("account.id"))
	a.send("POST", resend, admin, nil).want(204)
	a.send("POST", resend, admin, nil).want(429)
	forgetLimits()
	newest := mail.lastToken()
	activate := func(token string) response {
		return a.send("POST", "/api/auth/activation", "", M{"token": token, "password": password})
	}
	login := M{"email": "binh@example.test", "password": password}
	activate(first).want(409)
	a.send("POST", "/api/auth/session", "", login).want(401)
	activate(newest).want(204)
	activate(newest).want(409)
	a.send("POST", "/api/auth/session", "", login).want(200)

}

func TestAnOldActivationLinkDoesNothing(t *testing.T) {
	a := newApp(t)
	mail, _ := invitingBy(a)
	a.send("POST", "/api/accounts", a.with("accounts.update"),
		M{"first_name": "Binh", "last_name": "Tran", "email": "binh@example.test"}).want(201)
	a.db.VerificationCode.Update().SetExpiresAt(time.Now().Add(-time.Second)).ExecX(ctx)
	a.send("POST", "/api/auth/activation", "", M{"token": mail.lastToken(), "password": password}).want(409)
}

func TestALockedStaffMemberKeepsOnlyWhatEveryAccountHas(t *testing.T) {
	a := newApp(t)
	rootID, root := a.signUp(superAdmin)
	adminID, admin := a.signUp("admin@example.test")
	staffID, staff := a.signUp("staff@example.test")
	a.send("POST", fmt.Sprintf("/api/accounts/%d/permissions", adminID), root, M{"node": "accounts.update"}).want(201)
	a.send("POST", fmt.Sprintf("/api/accounts/%d/permissions", staffID), root, M{"node": "roles.view"}).want(201)
	clinic := a.role(root, "clinic", "audit_logs.view")
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", staffID), root, M{"role_id": clinic}).want(201)

	lock := func(id int64) string { return fmt.Sprintf("/api/accounts/%d/work-lock", id) }
	a.send("PUT", lock(staffID), staff, nil).want(403)
	a.send("PUT", lock(adminID), admin, nil).want(409)
	a.send("PUT", lock(rootID), admin, nil).want(409)
	a.send("GET", "/api/roles", staff, nil).want(200)
	a.send("GET", "/api/audit-logs", staff, nil).want(200)

	a.send("PUT", lock(staffID), admin, nil).want(204)
	a.send("GET", "/api/roles", staff, nil).want(403)
	a.send("GET", "/api/audit-logs", staff, nil).want(403)
	a.send("GET", "/api/auth/me", staff, nil).want(200)

	a.send("DELETE", lock(staffID), admin, nil).want(204)
	a.send("GET", "/api/roles", staff, nil).want(200)
	a.send("GET", "/api/audit-logs", staff, nil).want(200)
}

func TestOnlyTheClinicRenamesItsStaff(t *testing.T) {
	a := newApp(t)
	_, root := a.signUp(superAdmin)
	staffID, staff := a.signUp("staff@example.test")
	a.send("PATCH", "/api/profile", staff, M{"first_name": "Anh"}).want(200)
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", staffID), root, M{"role_id": a.role(root, "clinic")}).want(201)
	a.send("PATCH", "/api/profile", staff, M{"first_name": "Khac"}).want(409)
	// The form sends every field, changed or not.
	a.send("PATCH", "/api/profile", staff, M{"first_name": "Anh", "middle_name": "", "date_of_birth": "1991-01-31"}).want(200)

	path := fmt.Sprintf("/api/accounts/%d", staffID)
	a.send("PATCH", path, staff, M{"first_name": "Khac", "last_name": "Le"}).want(403)
	res := a.send("PATCH", path, root, M{"first_name": "Chi", "middle_name": "Thi", "last_name": "Le"}).want(200)
	if res.get("account.full_name") != "Chi Thi Le" {
		t.Errorf("got %s", res.Body)
	}
}

func TestALockedDoctorGetsNoNewWorkAndTheirPatientsCanBeHandedOver(t *testing.T) {
	p := newApp(t).treat()
	c := p.askForDoctor()
	shift := p.db.Shift.Create().SetAccountID(p.doctor.id).SetStartsAt(p.clinic.Now().Add(-time.Hour)).
		SetEndsAt(p.clinic.Now().Add(time.Hour)).SetConfirmedAt(p.clinic.Now()).SetSlotMinutes(30).SetPlaces(1).SetCreatedBy(p.doctor.id).SaveX(ctx)
	calendar := shifts.Calendar{}
	isWorking := func() bool {
		is, err := calendar.IsWorking(ctx, p.db, p.doctor.id, p.clinic.Now())
		p.noError(err)
		return is
	}
	p.check(isWorking(), "the doctor isn't in their shift")
	c.handOver(c.head).want(403)

	p.db.Account.UpdateOneID(p.doctor.id).SetWorkLockedAt(time.Now()).ExecX(ctx)
	p.check(!isWorking(), "a locked doctor counts as present")
	_, err := calendar.Hold(ctx, p.db, shift.ID, shift.StartsAt)
	p.check(err != nil, "a locked doctor can still be booked")
	p.check(p.clinic.RequireRoom(ctx, p.db, p.doctor.id) != nil, "a locked doctor still takes patients")
	c.handOver(c.head).want(200)
}

func TestALockEndsWhatWasLentAndBorrowed(t *testing.T) {
	w := newAway(t)
	w.lend(w.root, 0, 5).want(201)
	w.check(w.mayActAsHead(), "the stand-in has nothing")
	for _, who := range []person{w.head, w.standIn} {
		w.db.Account.UpdateOneID(who.id).SetWorkLockedAt(time.Now()).ExecX(ctx)
		w.check(!w.mayActAsHead(), "a lock left the lent role")
		w.db.Account.UpdateOneID(who.id).ClearWorkLockedAt().ExecX(ctx)
	}
}
