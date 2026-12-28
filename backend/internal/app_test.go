package internal_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/internal"
	"preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/dbtest"
)

const (
	password   = "Password123!"
	superAdmin = "root@example.test"
)

type app struct {
	*testing.T
	handler http.Handler
	db      *ent.Client
	sql     *sql.DB
}

func newApp(t *testing.T, change ...func(*config.Config)) *app {
	t.Helper()
	t.Parallel()
	client, sqlDB := dbtest.New(t)
	cfg := config.Config{
		AppName: "Test", JWTSecret: strings.Repeat("s", 32), JWTAccessTTL: 15 * time.Minute, JWTRefreshTTL: time.Hour,
		OTPTTL: 5 * time.Minute, SuperAdmins: []string{superAdmin}, S3Endpoint: fakeBucket(t), S3PrivateBucket: "private",
	}
	for _, set := range change {
		set(&cfg)
	}
	handler, _ := internal.NewApp(cfg, client, embedder(t, cfg.OpenAIBaseURL, "first"))
	return &app{T: t, handler: handler, db: client, sql: sqlDB}
}

// fakeBucket keeps objects in memory.
func fakeBucket(t *testing.T) string {
	var objects sync.Map
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			content, _ := io.ReadAll(r.Body)
			objects.Store(r.URL.Path, content)
		case http.MethodGet:
			content, ok := objects.Load(r.URL.Path)
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(content.([]byte))
		case http.MethodDelete:
			objects.Delete(r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

type response struct {
	*httptest.ResponseRecorder
	t *testing.T
}

func (a *app) send(method, path, token string, body any, header ...string) response {
	a.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			a.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, &payload)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	return response{w, a.T}
}

func (r response) want(status int) response {
	r.t.Helper()
	if r.Code != status {
		r.t.Fatalf("got status %d, want %d: %s", r.Code, status, r.Body)
	}
	return r
}

// get reads a value such as "role.id" or "roles.0.id" from the JSON body.
func (r response) get(path string) any {
	r.t.Helper()
	var value any
	if err := json.Unmarshal(r.Body.Bytes(), &value); err != nil {
		r.t.Fatal(err)
	}
	for key := range strings.SplitSeq(path, ".") {
		if list, ok := value.([]any); ok {
			i, err := strconv.Atoi(key)
			if err != nil || i >= len(list) {
				r.t.Fatalf("no %q in %s", path, r.Body)
			}
			value = list[i]
			continue
		}
		value = value.(map[string]any)[key]
	}
	return value
}

type M = map[string]any

// signUp registers an account with a verified email.
func (a *app) signUp(email string) (int64, string) {
	a.Helper()
	res := a.send("POST", "/api/auth/register", "", M{
		"first_name": "An", "last_name": "Nguyen", "email": email, "password": password,
		"biological_sex": "female", "date_of_birth": "1990-01-31",
	}).want(201)
	acc := a.db.Account.Query().Where(account.EmailEQ(email)).OnlyX(context.Background())
	acc.Update().SetEmailVerifiedAt(time.Now()).ExecX(context.Background())
	return acc.ID, res.get("access_token").(string)
}

func (a *app) role(token, name string, nodes ...string) int64 {
	a.Helper()
	id := int64(a.send("POST", "/api/roles", token, M{"name": name, "label": name, "weight": 1}).want(201).get("role.id").(float64))
	for _, node := range nodes {
		a.send("POST", fmt.Sprintf("/api/roles/%d/permissions", id), token, M{"node": node}).want(201)
	}
	return id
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

func TestADatabaseFailureDoesNotLookLikeASignOut(t *testing.T) {
	a := newApp(t)
	a.signUp("an@example.test")
	login := M{"email": "an@example.test", "password": password}
	cookie := a.send("POST", "/api/auth/session", "", login).want(200).Result().Cookies()[0]
	_ = a.sql.Close()
	a.send("POST", "/api/auth/session/tokens", "", nil, "Cookie", cookie.Name+"="+cookie.Value).want(500)
	a.send("POST", "/api/auth/session", "", login).want(500)
}

func TestRegistrationReportsMistakes(t *testing.T) {
	a := newApp(t)
	longEmail := strings.Repeat("a", 60) + "@" + strings.Repeat(strings.Repeat("b", 60)+".", 4) + "com"
	for _, change := range []M{{"first_name": "  "}, {"last_name": " "}, {"email": longEmail}, {"password": "short"},
		{"biological_sex": "other"}, {"date_of_birth": "2999-01-01"}} {
		in := M{"first_name": "An", "last_name": "Nguyen", "email": "an@example.test", "password": password,
			"biological_sex": "female", "date_of_birth": "1990-01-31"}
		maps.Copy(in, change)
		a.send("POST", "/api/auth/register", "", in).want(422)
	}
}

func TestTheProfileTakesADateAndClearsTheMiddleName(t *testing.T) {
	a := newApp(t)
	_, token := a.signUp("an@example.test")
	res := a.send("PATCH", "/api/profile", token, M{
		"middle_name": "Van", "date_of_birth": "1990-01-31", "biological_sex": "female",
	}).want(200)
	if res.get("account.date_of_birth") != "1990-01-31" || res.get("account.full_name") != "An Van Nguyen" {
		t.Errorf("got %s", res.Body)
	}
	if name := a.send("PATCH", "/api/profile", token, M{"middle_name": ""}).want(200).get("account.full_name"); name != "An Nguyen" {
		t.Errorf("got %q", name)
	}
	a.send("PATCH", "/api/profile", token, M{"date_of_birth": "2999-01-01"}).want(422)
}

func TestNobodyChangesPermissionsTheyDoNotHold(t *testing.T) {
	a := newApp(t)
	_, root := a.signUp(superAdmin)
	managerID, manager := a.signUp("manager@example.test")
	all := a.role(root, "everything", "*")
	own := a.role(root, "manager", "roles.*", "accounts.*", "patients.view")
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", managerID), root, M{"role_id": own}).want(201)

	rolePermissions := fmt.Sprintf("/api/roles/%d/permissions", own)
	accountPermissions := fmt.Sprintf("/api/accounts/%d/permissions", managerID)
	for _, node := range []string{"*", "patients.*", "audit_logs.view"} {
		a.send("POST", rolePermissions, manager, M{"node": node}).want(403)
		a.send("POST", accountPermissions, manager, M{"node": node}).want(403)
	}
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", managerID), manager, M{"role_id": all}).want(403)
	a.send("POST", fmt.Sprintf("/api/roles/%d/parents", own), manager, M{"parent_role_id": all}).want(403)

	// Removing a denial, or outranking it, gives access too...
	deny := a.send("POST", accountPermissions, root, M{"node": "audit_logs.view", "allowed": false}).want(201).get("permission.id")
	a.send("DELETE", fmt.Sprintf("%s/%v", accountPermissions, deny), manager, nil).want(403)
	a.send("PATCH", fmt.Sprintf("/api/roles/%d", all), manager, M{"weight": 0}).want(403)
	a.send("GET", "/api/audit-logs", manager, nil).want(403)

	// They still manage what they do hold.
	a.send("POST", rolePermissions, manager, M{"node": "patients.view", "allowed": true}).want(201)
}

func TestSettingTheSameGrantAtOnceKeepsOneRow(t *testing.T) {
	a := newApp(t)
	id, root := a.signUp(superAdmin)
	role := a.role(root, "clinic")
	expiry := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)

	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			// The same scope, whatever the order of its keys...
			scope := M{"clinic_id": "1", "room": "2"}
			a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", id), root, M{"role_id": role, "context": scope}).want(201)
			a.send("POST", fmt.Sprintf("/api/roles/%d/permissions", role), root,
				M{"node": "patients.view", "context": scope, "allowed": i%2 == 0, "expires_at": expiry}).want(201)
		})
	}
	wg.Wait()

	ctx := context.Background()
	if n := a.db.AccountRole.Query().CountX(ctx); n != 1 {
		t.Errorf("%d assignments", n)
	}
	if n := a.db.PermissionNode.Query().CountX(ctx); n != 1 {
		t.Errorf("%d nodes", n)
	}
	// Setting it again without an expiry clears the old one.
	a.send("POST", fmt.Sprintf("/api/roles/%d/permissions", role), root,
		M{"node": "patients.view", "context": M{"clinic_id": "1", "room": "2"}}).want(201)
	if node := a.db.PermissionNode.Query().OnlyX(ctx); node.ExpiresAt != nil || !node.Allowed {
		t.Errorf("got %v", node)
	}
}

func TestRolesAreDeletedWithEverythingThatNamesThem(t *testing.T) {
	a := newApp(t)
	id, root := a.signUp(superAdmin)
	parent, child := a.role(root, "parent", "patients.view"), a.role(root, "child")
	a.send("POST", fmt.Sprintf("/api/roles/%d/parents", child), root, M{"parent_role_id": parent}).want(201)
	a.send("POST", fmt.Sprintf("/api/roles/%d/parents", parent), root, M{"parent_role_id": child}).want(422)
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", id), root, M{"role_id": parent}).want(201)

	a.send("DELETE", fmt.Sprintf("/api/roles/%d", parent), root, nil).want(204)

	ctx := context.Background()
	if n := a.db.PermissionNode.Query().CountX(ctx) + a.db.AccountRole.Query().CountX(ctx) + a.db.RoleParent.Query().CountX(ctx); n != 0 {
		t.Errorf("%d rows still name the role", n)
	}
}

func TestMissingRolesAndAccountsAreNotFound(t *testing.T) {
	a := newApp(t)
	id, root := a.signUp(superAdmin)
	role := a.role(root, "nurse")
	a.send("POST", "/api/roles/999999/permissions", root, M{"node": "*"}).want(404)
	a.send("POST", "/api/roles/999999/parents", root, M{"parent_role_id": role}).want(404)
	a.send("POST", fmt.Sprintf("/api/roles/%d/parents", role), root, M{"parent_role_id": 999999}).want(404)
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", id), root, M{"role_id": 999999}).want(404)
	a.send("POST", "/api/accounts/999999/roles", root, M{"role_id": role}).want(404)
	a.send("POST", "/api/accounts/999999/permissions", root, M{"node": "*"}).want(404)
}

func TestManagementResponsesNameWhatTheyList(t *testing.T) {
	a := newApp(t)
	id, root := a.signUp(superAdmin)
	role := a.role(root, "nurse", "patients.view")
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", id), root, M{"role_id": role}).want(201)

	listed := a.send("GET", "/api/roles", root, nil).want(200).get("roles").([]any)
	if nurse := listed[0].(M); nurse["name"] != "nurse" || len(nurse["permissions"].([]any)) != 1 {
		t.Errorf("got %v", nurse)
	}
	listed = a.send("GET", "/api/accounts", root, nil).want(200).get("accounts").([]any)
	if acc := listed[0].(M); acc["is_super_admin"] != true || acc["roles"].([]any)[0].(M)["label"] != "nurse" {
		t.Errorf("got %v", acc)
	}
	res := a.send("GET", fmt.Sprintf("/api/accounts/%d/permissions", id), root, nil).want(200)
	if res.get("roles").([]any)[0].(M)["role"].(M)["name"] != "nurse" || len(res.get("direct_permissions").([]any)) != 0 {
		t.Errorf("got %s", res.Body)
	}
	log := a.send("GET", "/api/audit-logs", root, nil).want(200).get("logs").([]any)[0].(M)
	if log["action"] != "account.role_assigned" || log["target"] != "An Nguyen" || log["actor"].(M)["email"] != superAdmin {
		t.Errorf("got %v", log)
	}
}

func TestAccessLogsCannotBeChanged(t *testing.T) {
	a := newApp(t)
	a.signUp("an@example.test")
	for _, statement := range []string{
		"UPDATE access_logs SET action = 'nothing'", "DELETE FROM access_logs", "TRUNCATE access_logs",
	} {
		if _, err := a.sql.Exec(statement); err == nil {
			t.Errorf("%s was accepted", statement)
		}
	}
}

func TestTheServerNeedsAStrongJWTSecret(t *testing.T) {
	for _, secret := range []string{"", "change-me-in-production"} {
		if (config.Config{JWTSecret: secret}).Validate() == nil {
			t.Errorf("accepted %q", secret)
		}
	}
}

func TestRegistrationTakesTheWholeProfile(t *testing.T) {
	a := newApp(t)
	res := a.send("POST", "/api/auth/register", "", M{
		"first_name": " An ", "middle_name": "  ", "last_name": "Nguyen", "email": "an@example.test", "password": password,
		"biological_sex": "female", "date_of_birth": "1990-01-31",
	}).want(201)
	if res.get("account.full_name") != "An Nguyen" || res.get("account.biological_sex") != "female" ||
		res.get("account.date_of_birth") != "1990-01-31" {
		t.Errorf("got %v", res.get("account"))
	}
}

func TestACodeTakesThreeGuessesEvenAtOnce(t *testing.T) {
	a := newApp(t)
	ctx := context.Background()
	id, _ := a.signUp("an@example.test")
	a.db.Account.UpdateOneID(id).ClearEmailVerifiedAt().ExecX(ctx)
	a.db.VerificationCode.Update().SetCodeHash(auth.HashToken("123456")).ExecX(ctx)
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
