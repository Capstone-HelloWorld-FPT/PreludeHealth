package api_test

import (
	"fmt"
	"testing"
)

func TestTheSignInEmailChangesOnceTheNewAddressAndThePasswordConfirmIt(t *testing.T) {
	a := newApp(t)
	mail, forgetLimits := invitingBy(a)
	admin := a.with("accounts.update")
	id, token := a.signUp("old@example.test")
	path := fmt.Sprintf("/api/accounts/%d/email-changes", id)
	ask := func(email string) response { return a.send("POST", path, admin, M{"email": email}) }
	confirm := func(token, password string) response {
		return a.send("POST", "/api/auth/email-changes/confirmation", "", M{"token": token, "password": password})
	}
	signIn := func(email string) response {
		return a.send("POST", "/api/auth/session", "", M{"email": email, "password": password})
	}
	a.send("POST", path, token, M{"email": "new@example.test"}).want(403)
	ask("Old@example.test").want(422)
	a.signUp("taken@example.test")
	ask("taken@example.test").want(422)

	ask("typo@example.test").want(204)
	a.check(mail.sent[0].To[0] == "typo@example.test" && mail.sent[1].To[0] == "old@example.test", "the wrong people were told")
	a.emailed("email_change", "first-link")
	forgetLimits()
	ask("New@example.test").want(204)
	a.emailed("email_change", "the-link")

	// A link to choose a new password, sent to the old address before the change, dies with it.
	a.send("POST", "/api/auth/password-resets", "", M{"email": "old@example.test"}).want(204)
	a.emailed("password_reset", "123456")
	confirm("first-link", password).want(409)
	confirm("the-link", "wrong").want(422)
	signIn("old@example.test").want(200)
	confirm("the-link", password).want(204)
	confirm("the-link", password).want(409)
	signIn("old@example.test").want(401)
	signIn("new@example.test").want(200)
	a.send("POST", "/api/auth/password-resets/confirmation", "",
		M{"email": "new@example.test", "code": "123456", "password": "another-one"}).want(422)

	rootID, _ := a.signUp(superAdmin)
	a.send("POST", fmt.Sprintf("/api/accounts/%d/email-changes", rootID), admin, M{"email": "x@example.test"}).refused("super_admin")
}

func TestAnEmailTakenMeanwhileIsNotTakenOver(t *testing.T) {
	a := newApp(t)
	id, _ := a.signUp("old@example.test")
	a.send("POST", fmt.Sprintf("/api/accounts/%d/email-changes", id), a.with("accounts.update"), M{"email": "new@example.test"}).want(204)
	a.emailed("email_change", "the-link")
	a.signUp("new@example.test")
	a.send("POST", "/api/auth/email-changes/confirmation", "", M{"token": "the-link", "password": password}).refused("email_taken")
}

func TestTheReceptionCorrectsAPatientsEmail(t *testing.T) {
	a := newApp(t)
	desk := a.person(registrarMay...)
	id := a.post(desk, "/api/patients", newPatient(M{"uses_app": true, "account_email": "typo@example.test"})).want(201).id("patient.id").String()
	path := "/api/patients/" + id
	a.emailed("account_activation", "the-first-link")

	// Nobody has the account yet, so the correction applies at once.
	a.post(desk, path+"/email-changes", M{"email": "binh@example.test"}).want(204)
	a.get(desk, path).want(200).is("patient.account_email", "binh@example.test").is("patient.is_awaiting_activation", true)
	a.emailed("account_activation", "the-link")
	activate := func(token string) response {
		return a.send("POST", "/api/auth/activation", "", M{"token": token, "password": password, "accepts_terms": true})
	}
	activate("the-first-link").want(409)
	activate("the-link").want(204)

	other := a.post(desk, "/api/patients", newPatient(M{"phone": "0900000009"})).want(201).id("patient.id").String()
	a.post(desk, "/api/patients/"+other+"/email-changes", M{"email": "an@example.test"}).refused("no_account")
	a.post(a.person(deskMay...), path+"/email-changes", M{"email": "an@example.test"}).want(403)
}
