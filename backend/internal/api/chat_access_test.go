package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/internal/api"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/rbac"
)

func TestWithoutAnApprovedProviderNothingIsSentToAnAIService(t *testing.T) {
	var calls atomic.Int32
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(service.Close)
	var cfg config.Config
	a := newApp(t, func(c *config.Config) {
		c.AIAPIKey, c.AIBaseURL = "test", service.URL
		c.ChatModel, c.OCRModel, c.EmbeddingsModel = "test/chat", "test/reader", "test/embeddings"
		cfg = *c
	})

	a.check(api.NewEmbedder(cfg) == nil, "guidelines could still be embedded")
	a.check(api.NewPageReader(cfg) == nil, "PDFs could still be read")

	staff := a.person(rbac.GuidelinesAsk)
	a.post(staff, "/api/chat-messages", M{"messages": []M{said("user", "Bại não là gì?")}}).want(503)

	patient := a.treat()
	technique := a.technique("Tập ngồi")
	a.get(patient.doctor, patient.path("/exercise-sources?technique_ids="+technique.String())).want(503)
	reader := a.with("guidelines.*")
	document := a.uploadDocument(reader, tinyPDF(1)).want(201).get("document.id")
	a.send("POST", fmt.Sprintf("/api/documents/%v/processing", document), reader, M{"from": 1, "to": 1}).want(503)

	patient.approved(technique)
	a.post(patient.account, patient.path("/alerts"), M{"client_key": uuid.NewString(), "symptoms": []string{"pain"}}).want(201)

	a.check(calls.Load() == 0, "something was sent to the AI service")
}

func TestTheAssistantAsksForNoToolThatSearchesTheWeb(t *testing.T) {
	models, err := url.Parse(fakeModels(t))
	if err != nil {
		t.Fatal(err)
	}
	var offered sync.Map
	forward := httputil.NewSingleHostReverseProxy(models)
	watched := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var request struct{ Tools []struct{ Name string } }
		if r.URL.Path == "/v1/messages" && json.Unmarshal(body, &request) == nil {
			for _, tool := range request.Tools {
				offered.Store(tool.Name, true)
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		forward.ServeHTTP(w, r)
	}))
	t.Cleanup(watched.Close)

	a := newApp(t, withChat(watched.URL))
	a.ask(a.with("guidelines.ask"), said("user", "Bại não là gì?"))

	var names []string
	offered.Range(func(name, _ any) bool {
		names = append(names, fmt.Sprint(name))
		return true
	})
	if !slices.Equal(names, []string{"searchGuidelines"}) {
		t.Errorf("the model was offered %v", names)
	}
}
