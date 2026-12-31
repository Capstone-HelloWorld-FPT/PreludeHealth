package api_test

import (
	"context"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"preludehealth/backend/ent/account"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/config"
)

func TestRegistrationTakesTheWholeProfile(t *testing.T) {
	a := newApp(t)
	res := a.send("POST", "/api/auth/register", "", M{
		"first_name": " An ", "middle_name": "  ", "last_name": "Nguyen", "email": superAdmin, "password": password,
		"biological_sex": "female", "date_of_birth": "1990-01-31", "accepts_terms": true,
	}).want(201)
	if res.get("account.full_name") != "An Nguyen" || res.get("account.biological_sex") != "female" ||
		res.get("account.date_of_birth") != "1990-01-31" {
		t.Errorf("got %v", res.get("account"))
	}
}

func TestRegistrationReportsMistakes(t *testing.T) {
	a := newApp(t)
	longEmail := strings.Repeat("a", 60) + "@" + strings.Repeat(strings.Repeat("b", 60)+".", 4) + "com"
	for _, change := range []M{{"first_name": "  "}, {"last_name": " "}, {"email": longEmail}, {"password": "short"},
		{"biological_sex": "other"}, {"date_of_birth": "2999-01-01"}} {
		in := M{"first_name": "An", "last_name": "Nguyen", "email": superAdmin, "password": password,
			"biological_sex": "female", "date_of_birth": "1990-01-31", "accepts_terms": true}
		maps.Copy(in, change)
		a.send("POST", "/api/auth/register", "", in).want(422)
	}
}

func TestACodeTakesThreeGuessesEvenAtOnce(t *testing.T) {
	a := newApp(t)
	ctx := context.Background()
	id, _ := a.signUp("an@example.test")
	a.db.Account.UpdateOneID(id).ClearEmailVerifiedAt().ExecX(ctx)
	a.db.VerificationCode.Create().SetAccountID(id).SetCodeHash(authn.HashToken("123456")).
		SetExpiresAt(time.Now().Add(time.Minute)).ExecX(ctx)
	verify := func(code string) response {
		return a.send("POST", "/api/auth/verify-email", "", M{"email": "an@example.test", "code": code})
	}

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { verify("000000") })
	}
	wg.Wait()
	if attempts := a.db.VerificationCode.Query().OnlyX(ctx).Attempts; attempts != 3 {
		t.Errorf("%d guesses were taken", attempts)
	}
	verify("123456").want(422)
}

func TestFiveWrongPasswordsLockTheAccount(t *testing.T) {
	a := newApp(t)
	id, _ := a.signUp("an@example.test")
	for range 5 {
		a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": "wrong"}).want(401)
	}
	right := M{"email": "an@example.test", "password": password}
	a.send("POST", "/api/auth/session", "", right).want(401)

	a.db.Account.UpdateOneID(id).SetLockedUntil(time.Now().Add(-time.Second)).ExecX(context.Background())
	a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": "a typo"}).want(401)
	a.send("POST", "/api/auth/session", "", right).want(200)
}

func TestRenewingTheSessionAtOnceNeverSignsOut(t *testing.T) {
	a := newApp(t)
	a.signUp("an@example.test")
	login := a.send("POST", "/api/auth/session", "", M{"email": "An@Example.test", "password": password}).want(200)
	cookie := login.Result().Cookies()[0]

	var wg sync.WaitGroup
	statuses := make([]int, 8)
	for i := range statuses {
		wg.Go(func() {
			statuses[i] = a.send("POST", "/api/auth/session/tokens", "", nil, "Cookie", cookie.Name+"="+cookie.Value).Code
		})
	}
	wg.Wait()

	for _, status := range statuses {
		if status != 200 {
			t.Errorf("got status %d", status)
		}
	}
	// Another tab still holds the first access token.
	a.send("GET", "/api/auth/me", login.get("access_token").(string), nil).want(200)
}

func TestTheRustBackendsCookieDoesNotEndTheSession(t *testing.T) {
	a := newApp(t)
	a.signUp("an@example.test")
	login := a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": password}).want(200)
	cookie := login.Result().Cookies()[0]
	a.send("POST", "/api/auth/session/tokens", "", nil,
		"Cookie", cookie.Name+"="+cookie.Value+"; prelude_refresh_token=old").want(200)
}

func TestAReloadWhileTheSessionIsRenewedKeepsIt(t *testing.T) {
	a := newApp(t)
	a.signUp("an@example.test")
	login := a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": password}).want(200)
	renew := func(cookie string) response {
		return a.send("POST", "/api/auth/session/tokens", "", nil, "Cookie", cookie)
	}
	header := func(r response) string {
		cookie := r.Result().Cookies()[0]
		return cookie.Name + "=" + cookie.Value
	}
	first := header(login)
	renew(first).want(200) // The page is gone before this reply arrives, twice.
	renew(first).want(200)
	second := header(renew(first).want(200))

	a.db.RefreshToken.Update().SetUpdatedAt(time.Now().Add(-time.Minute)).ExecX(context.Background())
	renew(first).want(401)
	renew(second).want(200)
	a.send("DELETE", "/api/auth/session", "", nil, "Cookie", second).want(204)
	renew(second).want(401)
}

func TestARevokedSessionStopsEverywhere(t *testing.T) {
	a := newApp(t)
	id, token := a.signUp("an@example.test")
	a.send("GET", "/api/profile/avatar", token, nil).want(404)
	a.send("POST", "/api/chat-messages", token, nil).want(403)

	a.db.RefreshToken.Update().SetRevokedAt(time.Now()).ExecX(context.Background())
	for _, path := range []string{"GET /api/auth/me", "GET /api/profile/avatar", "POST /api/chat-messages"} {
		method, path, _ := strings.Cut(path, " ")
		a.send(method, path, token, nil).want(401)
	}

	token = a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": password}).
		want(200).get("access_token").(string)
	a.db.Account.UpdateOneID(id).SetStatus(account.StatusSuspended).ExecX(context.Background())
	a.send("GET", "/api/profile/avatar", token, nil).want(401)
}

func TestADatabaseFailureDoesNotLookLikeASignOut(t *testing.T) {
	a := newApp(t)
	a.signUp("an@example.test")
	login := M{"email": "an@example.test", "password": password}
	cookie := a.send("POST", "/api/auth/session", "", login).want(200).Result().Cookies()[0]
	_ = a.sql.Close()
	a.send("POST", "/api/auth/session/tokens", "", nil, "Cookie", cookie.Name+"="+cookie.Value).want(500)
	a.send("POST", "/api/auth/session", "", login).want(500)
}

func TestTheServerNeedsAStrongJWTSecret(t *testing.T) {
	for _, secret := range []string{"", "change-me-in-production"} {
		if (config.Config{JWTSecret: secret}).Validate() == nil {
			t.Errorf("accepted %q", secret)
		}
	}
}
