package api_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/internal/features/treatment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

// mp4 is the smallest file that says it lasts that long.
func mp4(seconds uint32) []byte {
	box := func(name string, content []byte) []byte {
		out := binary.BigEndian.AppendUint32(nil, uint32(8+len(content)))
		return append(append(out, name...), content...)
	}
	header := make([]byte, 100)
	binary.BigEndian.PutUint32(header[12:], 1000)
	binary.BigEndian.PutUint32(header[16:], seconds*1000)
	return append(box("ftyp", []byte("isom\x00\x00\x02\x00")), box("moov", box("mvhd", header))...)
}

func (t *treated) file(who person, method, path string, content []byte) *httptest.ResponseRecorder {
	t.T.Helper()
	req := httptest.NewRequestWithContext(t.T.Context(), method, path, bytes.NewReader(content))
	req.Header.Set("Authorization", "Bearer "+who.token)
	w := httptest.NewRecorder()
	t.handler.ServeHTTP(w, req)
	return w
}

func TestExercisesAtHomeNeedAnAddressAndShowOneOfFourStates(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	p.get(p.account, "/api/me/home").want(200).is("state", "no_roadmap").is("emergency_number", "113")
	p.inTraining(everyDay(a.useExercises()["34"]))
	p.get(p.account, "/api/me/home").want(200).is("state", "active")

	a.clinic.DB.Patient.UpdateOneID(p.patient.ID).ClearTrainingAddress().ExecX(t.Context())
	p.get(p.account, "/api/me/exercises").want(200).is("state", "no_address").has("exercises", 0)
	address := "/api/patients/" + p.patient.ID.String() + "/training-address"
	p.put(p.account, address, M{"address": "5 Đường Thử"}).want(403)
	p.put(a.person(rbac.PatientsUpdate), address, M{"address": "5 Đường Thử"}).want(200)
	p.get(p.account, "/api/me/exercises").want(200).is("state", "active").has("exercises", 1)
}

func TestALateMarkForAStoppedExerciseIsKept(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	p.inTraining(everyDay(a.useExercises()["34"]))
	item := p.get(p.account, "/api/me/exercises").want(200).id("exercises.0.id")
	path := "/api/me/exercises/" + item.String() + "/results"
	before := a.clinic.Now().Add(-time.Hour)
	p.post(p.account, "/api/episodes/"+p.episode.String()+"/alerts", M{"client_key": uuid.New(), "symptoms": []string{"pain"}}).want(201)

	p.post(p.account, path, M{"client_key": uuid.New(), "result": "done"}).refused("alert_open")
	p.post(p.account, path, M{"client_key": uuid.New(), "result": "done", "done_at": before}).want(201)
	p.get(p.doctor, p.path("/exercise-results")).want(200).has("results", 1)
}

func TestAVideoNeedsTheConsentAndIsShownToFew(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	p.inTraining(everyDay(a.useExercises()["34"]))
	item := p.get(p.account, "/api/me/exercises").want(200).id("exercises.0.id")
	p.post(p.account, "/api/me/exercises/"+item.String()+"/results", M{"client_key": uuid.New(), "result": "done"}).want(201)
	result := p.get(p.account, p.path("/exercise-results")).want(200).id("results.0.id")
	upload := "/api/exercise-results/" + result.String() + "/video"

	expect := func(got *httptest.ResponseRecorder, status int) {
		t.Helper()
		if got.Code != status {
			t.Fatalf("status %d, want %d: %s", got.Code, status, got.Body)
		}
	}
	expect(p.file(p.account, http.MethodPut, upload, mp4(30)), 422)
	a.fakes.Purposes = map[uuid.UUID][]care.Purpose{p.patient.ID: {care.VideoPurpose}}
	expect(p.file(p.account, http.MethodPut, upload, mp4(121)), 422)
	expect(p.file(p.account, http.MethodPut, upload, []byte("not a video at all")), 422)
	expect(p.file(p.doctor, http.MethodPut, upload, mp4(30)), 403)
	expect(p.file(p.account, http.MethodPut, upload, mp4(120)), 201)
	expect(p.file(p.account, http.MethodPut, upload, mp4(30)), 409)

	video := p.get(p.doctor, p.path("/exercise-results")).want(200).id("results.0.video_id")
	seen := p.file(p.doctor, http.MethodGet, "/api/exercise-videos/"+video.String(), nil)
	expect(seen, 200)
	if content, _ := io.ReadAll(seen.Body); !bytes.Equal(content, mp4(120)) {
		t.Fatal("another file came back")
	}
	expect(p.file(a.person(deskMay...), http.MethodGet, "/api/exercise-videos/"+video.String(), nil), 403)
	log := p.get(p.account, "/api/me/access-log").want(200)
	for _, entry := range log.get("entries").([]any) {
		if entry.(map[string]any)["action"] == "exercise.video_viewed" {
			return
		}
	}
	t.Fatalf("the view isn't logged: %s", log.Body)
}

func TestSkippedTrainingIsToldToStaffOnly(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	p.inTraining(everyDay(a.useExercises()["34"]))
	ctx := t.Context()
	// As if they had agreed ten days ago and never trained since.
	a.clinic.DB.TreatmentConsent.Update().SetDecidedAt(a.clinic.Now().AddDate(0, 0, -10)).ExecX(ctx)
	job := (&treatment.Feature{Clinic: a.clinic}).WarnSkipped
	for range 2 {
		if err := job(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.toldOfIncidents(p.doctor, "exercise.skipped_often"); got != 1 {
		t.Fatalf("the doctor was told %d times", got)
	}
	if got := a.toldOfIncidents(p.account, "exercise.skipped_often"); got != 0 {
		t.Fatalf("the patient was told %d times", got)
	}
}
