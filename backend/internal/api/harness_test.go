package api_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/internal/api"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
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
	clinic  *care.Clinic
	fakes   *fakes
	// ahead is how far the clinic's clock is from the real one.
	ahead time.Duration
}

func newApp(t *testing.T, change ...func(*config.Config)) *app {
	t.Helper()
	t.Parallel()
	client, sqlDB := dbtest.New(t)
	cfg := config.Config{
		AppName: "Test", JWTSecret: strings.Repeat("s", 32), JWTAccessTTL: 15 * time.Minute,
		OTPTTL: 5 * time.Minute, SuperAdmins: []string{superAdmin}, S3Endpoint: fakeBucket(t), S3PrivateBucket: "private",
		WebURL: "https://web.example.test",
	}
	for _, set := range change {
		set(&cfg)
	}
	a := &app{T: t, db: client, sql: sqlDB, clinic: api.NewClinic(cfg, client), fakes: &fakes{}}
	a.clinic.Ports = a.fakes.ports()
	a.clinic.Clock = func() time.Time { return time.Now().Add(a.ahead) }
	a.handler, _ = api.New(cfg, client, embedder(cfg.AIBaseURL, "first"), a.clinic)
	return a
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

// Hashing is slow on purpose.
var passwordHash = sync.OnceValues(func() (string, error) { return authn.HashPassword(password) })

// signUp makes an account with a verified email, and signs it in.
func (a *app) signUp(email string) (int64, string) {
	a.Helper()
	hash, err := passwordHash()
	if err != nil {
		a.Fatal(err)
	}
	acc := a.db.Account.Create().SetFirstName("An").SetLastName("Nguyen").SetEmail(email).SetPassword(hash).
		SetBiologicalSex(account.BiologicalSexFemale).SetDateOfBirth(time.Date(1990, 1, 31, 0, 0, 0, 0, time.UTC)).
		SetEmailVerifiedAt(time.Now()).SetTermsVersion("1").SetTermsAcceptedAt(time.Now()).SaveX(context.Background())
	res := a.send("POST", "/api/auth/session", "", M{"email": email, "password": password}).want(200)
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

// with signs up an account that holds the given permissions.
func (a *app) with(nodes ...string) string {
	a.Helper()
	id, token := a.signUp(uuid.NewString() + "@example.test")
	for _, node := range nodes {
		a.db.PermissionNode.Create().SetSubjectType(permissionnode.SubjectTypeAccount).SetSubjectID(id).
			SetNode(node).ExecX(context.Background())
	}
	return token
}
