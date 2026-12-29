package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"preludehealth/backend/ent/documentpage"
	"preludehealth/backend/internal/api"
	"preludehealth/backend/internal/features/documents"
	"preludehealth/backend/internal/platform/config"
)

// tinyPDF is a real PDF with blank pages and a title.
func tinyPDF(pages int) string {
	var out strings.Builder
	var offsets []int
	object := func(content string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), content)
	}
	out.WriteString("%PDF-1.4\n")
	var kids strings.Builder
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", i+4)
	}
	object("<< /Type /Catalog /Pages 2 0 R >>")
	object(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids.String()))
	object("<< /Title (Huong dan) /CreationDate (D:20140819093000+07'00') >>")
	for range pages {
		object("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 72 72] >>")
	}
	table := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 3 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, table)
	return out.String()
}

func (a *app) uploadDocument(token, content string) response {
	a.Helper()
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	part, _ := w.CreateFormFile("file", "HD_2014.pdf")
	_, _ = part.Write([]byte(content))
	_ = w.Close()
	r := httptest.NewRequest("POST", "/api/documents", &form)
	r.Header.Set("Content-Type", w.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	a.handler.ServeHTTP(recorder, r)
	return response{recorder, a.T}
}

// batchModel stands in for the batch endpoint. It reads every page but those in broken.
type batchModel struct {
	*httptest.Server
	batches map[string][]string
	byKey   map[string]string
	broken  map[string]bool
	down    bool
	running bool
}

func newBatchModel(t *testing.T) *batchModel {
	m := &batchModel{batches: map[string][]string{}, byKey: map[string]string{}, broken: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/messages/batches", func(w http.ResponseWriter, r *http.Request) {
		if m.down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if m.byKey[key] == "" {
			var in struct {
				Requests []struct {
					CustomID string `json:"custom_id"`
				}
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			id := fmt.Sprintf("batch_%d", len(m.batches)+1)
			m.byKey[key], m.batches[id] = id, []string{}
			for _, request := range in.Requests {
				m.batches[id] = append(m.batches[id], request.CustomID)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(M{"id": m.byKey[key]})
	})
	mux.HandleFunc("GET /v1/messages/batches/{id}", func(w http.ResponseWriter, r *http.Request) {
		if m.batches[r.PathValue("id")] == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		status := "ended"
		if m.running {
			status = "in_progress"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(M{"processing_status": status})
	})
	mux.HandleFunc("GET /v1/messages/batches/{id}/results", func(w http.ResponseWriter, r *http.Request) {
		for _, page := range m.batches[r.PathValue("id")] {
			result := M{"type": "succeeded", "message": M{"stop_reason": "end_turn", "content": []M{{"type": "text", "text": "# BẠI NÃO"}}}}
			if m.broken[page] {
				result = M{"type": "errored"}
			}
			_ = json.NewEncoder(w).Encode(M{"custom_id": page, "result": result})
		}
	})
	m.Server = httptest.NewServer(mux)
	t.Cleanup(m.Close)
	return m
}

func readingPagesWith(url string, kept *config.Config) func(*config.Config) {
	return func(cfg *config.Config) {
		cfg.AIAPIKey, cfg.AIBaseURL = "test", url
		cfg.OCRModel, cfg.AIApprovedProviders = "test", []string{"test"}
		*kept = *cfg
	}
}

func TestAnUploadedPDFIsReadIntoMarkdownOnRequest(t *testing.T) {
	model := newBatchModel(t)
	var cfg config.Config
	a := newApp(t, readingPagesWith(model.URL, &cfg))
	processor := documents.Processor{
		DB: a.db, Files: api.PrivateBucket(cfg), Reader: documents.NewBatchReader("test", model.URL, "test"),
	}
	run := func(steps ...func(context.Context) error) {
		t.Helper()
		for _, step := range steps {
			if err := step(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
	}
	token := a.with("guidelines.*")
	pdf := tinyPDF(3)

	uploaded := a.uploadDocument(token, pdf).want(201)
	for field, want := range map[string]any{
		"status": "uploaded", "page_count": 3.0, "pages_done": 0.0, "pdf_title": "Huong dan", "original_name": "HD_2014.pdf",
	} {
		if got := uploaded.get("document." + field); got != want {
			t.Errorf("%s is %v, want %v", field, got, want)
		}
	}
	path := fmt.Sprintf("/api/documents/%v", uploaded.get("document.id"))
	if again := a.uploadDocument(token, pdf).want(201); again.get("document.id") != uploaded.get("document.id") {
		t.Error("the same PDF was added twice")
	}
	run(processor.Send, processor.Collect)
	if len(model.batches) != 0 {
		t.Error("the PDF was read before anyone asked")
	}
	wantStatus := func(status string, pages float64) {
		t.Helper()
		got := a.send("GET", path, token, nil).want(200)
		if got.get("document.status") != status || got.get("document.pages_done") != pages || (got.get("document.error") != nil) != (status == "failed") {
			t.Fatalf("want %s with %v pages, got %s", status, pages, got.Body)
		}
	}

	model.down = true
	a.send("POST", path+"/processing", token, M{"from": 1, "to": 3}).want(202)
	a.send("POST", path+"/processing", token, M{"from": 1, "to": 3}).want(409)
	run(processor.Send)
	wantStatus("failed", 0)

	model.down, model.running, model.broken["page-2"] = false, true, true
	a.send("POST", path+"/processing", token, M{"from": 1, "to": 3}).want(202)
	run(processor.Send)
	// A server that stopped before saving the batch gets the same one again.
	d := a.db.Document.Query().OnlyX(context.Background())
	a.db.Document.UpdateOne(d).ClearBatchIds().SetUpdatedAt(d.UpdatedAt).ExecX(context.Background())
	run(processor.Send, processor.Collect)
	wantStatus("processing", 0)
	model.running = false
	run(processor.Send, processor.Collect)
	wantStatus("failed", 2)

	model.broken = nil
	before := len(model.batches)
	a.send("POST", path+"/processing", token, M{"from": 1, "to": 3}).want(202)
	run(processor.Send, processor.Collect)
	wantStatus("ready", 3)
	if last := model.batches[fmt.Sprintf("batch_%d", before+1)]; len(last) != 1 || last[0] != "page-2" {
		t.Errorf("trying again sent %v, want only the missing page", last)
	}
	if got := a.send("GET", path+"/pages", token, nil).want(200).get("pages.2.markdown"); got != "# BẠI NÃO" {
		t.Errorf("page 3 is %v", got)
	}
	if got := a.send("GET", path+"/file", token, nil).want(200).Body.String(); got != pdf {
		t.Error("the PDF came back changed")
	}
	if got := a.send("GET", "/api/documents", token, nil).want(200).get("documents.0.pages_done"); got != 3.0 {
		t.Errorf("the list shows %v pages", got)
	}
}

func TestOnlyTheChosenPagesAreRead(t *testing.T) {
	model := newBatchModel(t)
	var cfg config.Config
	a := newApp(t, readingPagesWith(model.URL, &cfg))
	processor := documents.Processor{
		DB: a.db, Files: api.PrivateBucket(cfg), Reader: documents.NewBatchReader("test", model.URL, "test"),
	}
	token := a.with("guidelines.*")
	path := fmt.Sprintf("/api/documents/%v", a.uploadDocument(token, tinyPDF(5)).want(201).get("document.id"))
	process := func(from, to int) response {
		return a.send("POST", path+"/processing", token, M{"from": from, "to": to})
	}
	for _, step := range []struct {
		from, to int
		sent     string
	}{{2, 3, "[page-2 page-3]"}, {1, 4, "[page-1 page-4]"}} {
		process(step.from, step.to).want(202)
		if err := errors.Join(processor.Send(t.Context()), processor.Collect(t.Context())); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(model.batches[fmt.Sprintf("batch_%d", len(model.batches))]); got != step.sent {
			t.Errorf("pages %d to %d sent %s, want %s", step.from, step.to, got, step.sent)
		}
		if got := a.send("GET", path, token, nil).want(200); got.get("document.status") != "ready" || got.get("document.from_page") != float64(step.from) {
			t.Errorf("got %s", got.Body)
		}
	}
	process(1, 4).want(409)
	a.db.DocumentPage.Delete().Where(documentpage.PageEQ(3)).ExecX(t.Context())
	for _, at := range []struct{ path, field string }{{path, "document"}, {"/api/documents", "documents.0"}} {
		if got := fmt.Sprint(a.send("GET", at.path, token, nil).want(200).get(at.field + ".pages_read")); got != "[map[from:1 to:2] map[from:4 to:4]]" {
			t.Errorf("%s says %s was read", at.path, got)
		}
	}
	process(0, 2).want(422)
	process(3, 2).want(422)
	process(5, 6).want(422)
}

func TestOnlyReadablePDFsAndAllowedPeopleGetIn(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.*")
	a.uploadDocument(token, "hello").want(422)
	uploaded := a.uploadDocument(token, tinyPDF(1)).want(201)
	path := fmt.Sprintf("/api/documents/%v", uploaded.get("document.id"))
	a.send("POST", path+"/processing", token, M{"from": 1, "to": 3}).want(503)

	viewer := a.with("guidelines.view")
	a.send("GET", path, viewer, nil).want(200)
	a.uploadDocument(viewer, tinyPDF(1)).want(403)
	a.send("POST", path+"/processing", viewer, M{"from": 1, "to": 1}).want(403)
	a.send("GET", path+"/file", a.with(), nil).want(403)
	a.send("GET", "/api/documents/999", token, nil).want(404)
}

// Whatever costs credit, or shows a document, is closed to strangers and to accounts without a permission.
func TestOutsidersCannotUseTheAI(t *testing.T) {
	model := newBatchModel(t)
	a := newApp(t, withChat(model.URL))
	id := a.uploadDocument(a.with("guidelines.import"), tinyPDF(1)).want(201).get("document.id")
	path := fmt.Sprintf("/api/documents/%v", id)
	for token, status := range map[string]int{"": 401, "made-up": 401, a.with(): 403} {
		a.uploadDocument(token, tinyPDF(2)).want(status)
		a.send("POST", path+"/processing", token, M{"from": 1, "to": 1}).want(status)
		a.send("POST", "/api/chat-messages", token, M{"messages": []M{said("user", "Bại não")}}).want(status)
		for _, get := range []string{"/api/documents", path, path + "/pages", path + "/file"} {
			a.send("GET", get, token, nil).want(status)
		}
	}
	if d := a.db.Document.Query().OnlyX(t.Context()); d.Status != "uploaded" {
		t.Errorf("an outsider started reading a PDF: %s", d.Status)
	}
}
