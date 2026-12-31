package api_test

import (
	"testing"
	"time"

	"preludehealth/backend/ent/refreshtoken"
)

func (a *app) idleFor(id int64, idle time.Duration) {
	a.db.RefreshToken.Update().Where(refreshtoken.AccountIDEQ(id)).SetLastActiveAt(time.Now().Add(-idle)).ExecX(ctx)
}

func TestAnIdleStaffSessionLocksUntilThePassword(t *testing.T) {
	a := newApp(t)
	id, token := a.signUp(superAdmin)
	ask := func(header ...string) response { return a.send("GET", "/api/auth/idle-lock", token, nil, header...) }
	ask().want(200).is("minutes", float64(15))

	// What the page asks for by itself doesn't keep the session open, what the person does.
	a.idleFor(id, 14*time.Minute)
	session := a.db.RefreshToken.Query().OnlyX(ctx)
	ask("X-Background", "true").want(200)
	a.check(a.db.RefreshToken.Query().OnlyX(ctx).LastActiveAt.Equal(*session.LastActiveAt), "a background request counted")
	ask().want(200)
	touched := a.db.RefreshToken.Query().OnlyX(ctx)
	a.check(time.Since(*touched.LastActiveAt) < time.Minute, "the activity wasn't written")
	a.check(touched.UpdatedAt.Equal(session.UpdatedAt), "the swapped refresh token lives longer")

	a.idleFor(id, 15*time.Minute)
	ask().want(403).is("code", "session_locked")
	a.send("GET", "/api/profile/avatar", token, nil).want(403).is("code", "session_locked")
	a.send("GET", "/api/auth/me", token, nil).want(200)
	ask().want(403)
	unlock := func(password string) response {
		return a.send("POST", "/api/auth/session/unlock", token, M{"password": password})
	}
	unlock("wrong").want(422)
	ask().want(403)
	unlock(password).want(204)
	ask().want(200)
}

func TestOnlyStaffSessionsLock(t *testing.T) {
	a := newApp(t)
	id, token := a.signUp("an@example.test")
	a.idleFor(id, 24*time.Hour)
	a.send("GET", "/api/auth/idle-lock", token, nil).want(200).is("minutes", nil)
}

func TestStaffStaySignedInForLessTime(t *testing.T) {
	a := newApp(t)
	lasts := func(id int64) time.Duration {
		s := a.db.RefreshToken.Query().Where(refreshtoken.AccountIDEQ(id)).OnlyX(ctx)
		return s.ExpiresAt.Sub(s.CreatedAt).Round(time.Hour)
	}
	staff, _ := a.signUp(superAdmin)
	a.check(lasts(staff) == 12*time.Hour, "staff stay for "+lasts(staff).String())

	id, _ := a.signUp("an@example.test")
	a.check(lasts(id) == 30*24*time.Hour, "a patient stays for "+lasts(id).String())
	res := a.send("POST", "/api/auth/session", "", M{"email": "an@example.test", "password": password}).want(200)
	a.db.RefreshToken.Delete().Where(refreshtoken.AccountIDEQ(id), refreshtoken.IDLT(a.db.RefreshToken.Query().
		Where(refreshtoken.AccountIDEQ(id)).Order(refreshtoken.ByID()).AllX(ctx)[1].ID)).ExecX(ctx)

	// Becoming staff shortens the session at its next renewal.
	a.db.PermissionNode.Create().SetSubjectType("account").SetSubjectID(id).SetNode("roles.view").ExecX(ctx)
	cookie := res.Result().Cookies()[0]
	a.send("POST", "/api/auth/session/tokens", "", nil, "Cookie", cookie.Name+"="+cookie.Value).want(200)
	a.check(lasts(id) == 12*time.Hour, "new staff stay for "+lasts(id).String())
}
