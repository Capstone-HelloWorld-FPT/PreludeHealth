package api_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/caregiverinvitation"
	"preludehealth/backend/ent/verificationcode"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
)

// emailed replaces what the newest unused email said, which only its reader knows.
func (a *app) emailed(purpose, secret string) {
	a.Helper()
	changed := a.db.VerificationCode.Update().Where(verificationcode.PurposeEQ(purpose), verificationcode.ConsumedAtIsNil()).
		SetCodeHash(authn.HashToken(secret)).SaveX(ctx)
	a.check(changed == 1, fmt.Sprintf("%d unused emails for %s", changed, purpose))
}

func TestAForgottenPasswordIsReplacedWithTheEmailedCode(t *testing.T) {
	a := newApp(t)
	id, token := a.signUp("an@example.test")
	forgot := func(email string) { a.send("POST", "/api/auth/password-resets", "", M{"email": email}).want(204) }
	reset := func(code string) response {
		return a.send("POST", "/api/auth/password-resets/confirmation", "",
			M{"email": "an@example.test", "code": code, "password": "another-one"})
	}
	forgot("nobody@example.test")
	a.check(a.db.VerificationCode.Query().CountX(ctx) == 0, "a code for nobody")

	forgot("An@Example.test")
	a.emailed("password_reset", "123456")
	for range 3 {
		reset("000000").want(422)
	}
	reset("123456").want(422)

	forgot("an@example.test")
	a.emailed("password_reset", "123456")
	a.db.Account.UpdateOneID(id).SetLockedUntil(time.Now().Add(time.Hour)).ExecX(ctx)
	reset("123456").want(204)
	reset("123456").want(422)
	a.send("GET", "/api/auth/me", token, nil).want(401)
	a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": password}).want(401)
	a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": "another-one"}).want(200)
}

func TestStaffWhoForgotTheirPasswordNeedTheAdministrator(t *testing.T) {
	a := newApp(t)
	rootID, root := a.signUp(superAdmin)
	staffID, staff := a.signUp("staff@example.test")
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", staffID), root, M{"role_id": a.role(root, "clinic", "roles.view")}).want(201)
	codesOf := func(id int64) int {
		return a.db.VerificationCode.Query().Where(verificationcode.AccountIDEQ(id), verificationcode.PurposeEQ("password_reset")).CountX(ctx)
	}
	a.send("POST", "/api/auth/password-resets", "", M{"email": "staff@example.test"}).want(204)
	a.check(codesOf(staffID) == 0, "staff got a code")

	path := fmt.Sprintf("/api/accounts/%d/password-links", staffID)
	a.send("POST", path, staff, nil).want(403)
	a.send("POST", path, root, nil).want(204)
	a.emailed("password_link", "the-link")
	a.send("GET", "/api/auth/me", staff, nil).want(200)
	a.send("POST", "/api/auth/activation", "", M{"token": "the-link", "password": "another-one"}).want(204)
	a.send("GET", "/api/auth/me", staff, nil).want(401)

	// Those who left the clinic, and super admins, have no administrator to ask.
	a.db.Account.UpdateOneID(staffID).SetWorkLockedAt(time.Now()).ExecX(ctx)
	a.send("POST", "/api/auth/password-resets", "", M{"email": "staff@example.test"}).want(204)
	a.send("POST", "/api/auth/password-resets", "", M{"email": superAdmin}).want(204)
	a.check(codesOf(staffID) == 1 && codesOf(rootID) == 1, "no code")
}

func TestChangingThePasswordEndsEverySession(t *testing.T) {
	a := newApp(t)
	_, first := a.signUp("an@example.test")
	second := a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": password}).want(200).get("access_token").(string)
	change := func(current string) response {
		return a.send("PUT", "/api/auth/password", second, M{"current_password": current, "new_password": "another-one"})
	}
	change("wrong").want(422)
	change(password).want(204)
	for _, token := range []string{first, second} {
		a.send("GET", "/api/auth/me", token, nil).want(401)
	}
	a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": "another-one"}).want(200)
}

func TestOnlyAnInvitedRelativeSignsUp(t *testing.T) {
	p := newApp(t).treat()
	p.fakes.DecisionMaker = care.DecisionMaker{Kind: care.PatientDecides}
	p.send("POST", "/api/caregiver-invitations", p.doctor.token, nil).want(404)
	p.send("POST", "/api/caregiver-invitations", p.account.token, nil).want(403)
	p.fakes.DecisionMaker.MayConsentToData = true
	invite := func() response { return p.send("POST", "/api/caregiver-invitations", p.account.token, nil) }
	code := invite().want(201).get("invitation.code").(string)

	signUp := func(email, code string, accepts bool) response {
		return p.send("POST", "/api/auth/register", "", M{
			"first_name": "Chi", "last_name": "Tran", "email": email, "password": password, "biological_sex": "female",
			"date_of_birth": "1990-01-31", "invitation_code": code, "accepts_terms": accepts,
		})
	}
	taken := p.db.Account.GetX(ctx, p.account.id).Email
	signUp(taken, "", true).want(422)
	signUp("chi@example.test", "AAAAA-AAAAA", true).want(422)
	signUp("chi@example.test", code, false).want(422)
	// The code is still good after a mistake.
	signUp(taken, code, true).want(409)
	signUp("chi@example.test", " "+strings.ToLower(code), true).want(201)
	signUp("dung@example.test", code, true).want(422)
	chi := p.db.Account.Query().Where(account.EmailEQ("chi@example.test")).OnlyX(ctx)
	p.check(chi.TermsAcceptedAt != nil, "the terms weren't recorded")
	p.check(*p.db.CaregiverInvitation.Query().OnlyX(ctx).UsedBy == chi.ID, "nobody knows whom the patient invited")

	old := invite().want(201).get("invitation.code").(string)
	p.db.CaregiverInvitation.Update().Where(caregiverinvitation.UsedAtIsNil()).SetExpiresAt(time.Now()).ExecX(ctx)
	signUp("dung@example.test", old, true).want(422)
	for range 5 {
		invite().want(201)
	}
	invite().refused("too_many_invitations")
	signUp(superAdmin, "", true).want(201)
}

func TestTheReceptionMakesAPatientsAccount(t *testing.T) {
	a := newApp(t)
	desk := a.person(registrarMay...)
	made := a.post(desk, "/api/patients", newPatient(M{"uses_app": true, "account_email": "Binh@Example.test"})).want(201).
		is("patient.has_account", true).is("patient.is_awaiting_activation", true)
	a.emailed("account_activation", "the-link")
	a.send("POST", "/api/auth/password-resets", "", M{"email": "binh@example.test"}).want(204)

	activate := func(token string, accepts bool) response {
		return a.send("POST", "/api/auth/activation", "", M{"token": token, "password": password, "accepts_terms": accepts})
	}
	activate("the-link", false).want(422)
	activate("the-link", true).want(204)
	login := M{"email": "binh@example.test", "password": password}
	a.send("POST", "/api/auth/session", "", login).want(200)
	owner := a.db.Account.Query().Where(account.EmailEQ("binh@example.test")).OnlyX(ctx)
	a.check(owner.TermsVersion != nil && owner.EmailVerifiedAt != nil, "the terms or the email weren't recorded")

	links := "/api/patients/" + made.id("patient.id").String()
	a.get(desk, links).want(200).is("patient.is_awaiting_activation", false)
	links += "/password-links"
	a.post(a.person(deskMay...), links, nil).want(403)
	a.post(desk, links, nil).want(204)
	a.emailed("password_link", "a-new-link")
	activate("a-new-link", false).want(204)

	_, root := a.signUp(superAdmin)
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", owner.ID), root, M{"role_id": a.role(root, "clinic")}).want(201)
	a.post(desk, links, nil).refused("staff_account")
}

func TestTheReceptionMakesARepresentativesAccount(t *testing.T) {
	p, desk := atTheDesk(t)
	p.assess(p.doctor, false).want(201)
	named := p.post(desk, p.about("/representatives"),
		p.represented(desk, M{"full_name": "Trần Thị Thu Hà", "account_email": "ha@example.test"})).want(201)
	owner := p.db.Account.Query().Where(account.EmailEQ("ha@example.test")).OnlyX(ctx)
	p.check(owner.LastName == "Trần" && *owner.MiddleName == "Thị Thu" && owner.FirstName == "Hà", "the name was split wrongly")
	p.post(desk, "/api/representatives/"+named.id("representative.id").String()+"/password-links", nil).want(204)
	p.emailed("account_activation", "the-link")
	p.send("POST", "/api/auth/activation", "", M{"token": "the-link", "password": password}).want(422)
}
