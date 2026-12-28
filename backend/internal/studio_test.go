package internal_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// The example pair from RFC 7636, appendix B, which Prelude Studio's tests use too.
const (
	verifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

func (a *app) studioCode(token string) string {
	a.Helper()
	return a.send("POST", "/api/auth/studio/authorizations", token, M{"code_challenge": challenge}).want(201).get("code").(string)
}

func TestTheStudioTradesAnApprovedCodeForTokensOnce(t *testing.T) {
	a := newApp(t)
	trade := M{"code": a.studioCode(a.with("guidelines.view")), "code_verifier": verifier}

	var wg sync.WaitGroup
	results := make([]response, 6)
	for i := range results {
		wg.Go(func() { results[i] = a.send("POST", "/api/auth/studio/session", "", trade) })
	}
	wg.Wait()
	var sessions []response
	for _, result := range results {
		if result.Code == 200 {
			sessions = append(sessions, result)
		} else {
			result.want(401)
		}
	}
	if len(sessions) != 1 {
		t.Fatalf("the code gave %d sessions", len(sessions))
	}
	if sessions[0].Header().Get("Set-Cookie") != "" || sessions[0].get("expires_in").(float64) < 800 {
		t.Errorf("got %s", sessions[0].Body)
	}
	a.send("GET", "/api/auth/me", sessions[0].get("access_token").(string), nil).want(200)
}

func TestAWrongVerifierSpendsTheCodeAndCodesExpire(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.view")
	code := a.studioCode(token)
	for _, tried := range []string{strings.Repeat("x", 43), verifier} {
		a.send("POST", "/api/auth/studio/session", "", M{"code": code, "code_verifier": tried}).want(401)
	}

	code = a.studioCode(token)
	a.db.StudioAuthorization.Update().SetExpiresAt(time.Now().Add(-time.Second)).ExecX(context.Background())
	a.send("POST", "/api/auth/studio/session", "", M{"code": code, "code_verifier": verifier}).want(401)
}

func TestOnlyAccountsThatMayViewGuidelinesCanAuthorizeTheStudio(t *testing.T) {
	a := newApp(t)
	a.send("POST", "/api/auth/studio/authorizations", "", M{"code_challenge": challenge}).want(401)
	a.send("POST", "/api/auth/studio/authorizations", a.with(), M{"code_challenge": challenge}).want(403)
}

func TestStudioRefreshTokensAreReplacedAndLogoutEndsTheSession(t *testing.T) {
	a := newApp(t)
	session := a.send("POST", "/api/auth/studio/session", "",
		M{"code": a.studioCode(a.with("guidelines.view")), "code_verifier": verifier}).want(200)
	first := M{"refresh_token": session.get("refresh_token")}

	renewed := a.send("POST", "/api/auth/studio/refresh", "", first).want(200)
	a.db.RefreshToken.Update().SetUpdatedAt(time.Now().Add(-time.Minute)).ExecX(context.Background())
	a.send("POST", "/api/auth/studio/refresh", "", first).want(401)

	second := M{"refresh_token": renewed.get("refresh_token")}
	a.send("POST", "/api/auth/studio/logout", "", second).want(204)
	a.send("POST", "/api/auth/studio/refresh", "", second).want(401)
	a.send("GET", "/api/auth/me", renewed.get("access_token").(string), nil).want(401)
}
