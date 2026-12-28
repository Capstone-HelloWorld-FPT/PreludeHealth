package internal_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/internal/features/guidelines"
)

var palsy = []string{"# BẠI NÃO", "## I. ĐẠI CƯƠNG\nTổn thương não không tiến triển.", "## II. ĐIỀU TRỊ\nKéo giãn gân gót 30 giây."}

// fakeModels embeds cerebral palsy on one axis and everything else on another. Its chat model searches for the question,
// then cites the first passage unless the question says "uncited".
func fakeModels(t *testing.T) string {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /embeddings", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Input []string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		var data []M
		for i, text := range in.Input {
			vector := make([]float32, 1024)
			if strings.Contains(strings.ToLower(text), "bại não") {
				vector[1] = 1
			} else {
				vector[0] = 1
			}
			data = append(data, M{"index": i, "embedding": vector})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(M{"data": data})
	})
	mux.HandleFunc("POST /chat/completions", completeChat)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func embedder(t *testing.T, url, model string) *guidelines.Embedder {
	t.Helper()
	e, err := guidelines.NewEmbedder(context.Background(), "test", url, model)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// reviewed starts a guideline whose blocks, one per page, are all approved, and returns its draft's path.
func (a *app) reviewed(token, number string, pages ...string) string {
	a.Helper()
	started := a.upload(token, a.guideline(token, number), uuid.NewString(), "%PDF-1.4 "+number).want(201)
	path := fmt.Sprintf("/api/guideline-revisions/%v", started.get("revision.id"))
	blank := []int{}
	for page := len(pages) + 1; page <= 3; page++ {
		blank = append(blank, page)
	}
	a.send("PUT", path+"/blank-pages", token, M{"blank_pages": blank}).want(200)
	for i, markdown := range pages {
		b := block(uuid.NewString(), i+1, markdown)
		b["status"] = "approved"
		a.sendBlocks(token, path, b).want(204)
	}
	return path
}

func (a *app) publish(token, revision, models string) {
	a.Helper()
	a.send("POST", revision+"/submission", token, nil).want(204)
	a.send("POST", revision+"/approval", token, nil).want(204)
	a.send("POST", revision+"/publication", token, nil).want(202)
	a.work(models, "first")
}

func (a *app) work(models, model string) {
	a.Helper()
	publisher := guidelines.Publisher{DB: a.db, Embedder: embedder(a.T, models, model)}
	if err := publisher.Work(context.Background()); err != nil {
		a.Fatal(err)
	}
}

func (a *app) search(models, model, question string) []guidelines.Passage {
	a.Helper()
	searcher := guidelines.Searcher{DB: a.db, Embedder: embedder(a.T, models, model)}
	passages, err := searcher.Search(context.Background(), question)
	if err != nil {
		a.Fatal(err)
	}
	return passages
}

func TestAReviewedDraftIsPublishedAndFound(t *testing.T) {
	a, models := newApp(t), fakeModels(t)
	token := a.with("guidelines.*")
	revision := a.reviewed(token, "3109/QĐ-BYT", palsy...)
	outline := a.send("GET", revision+"/outline", token, nil).want(200)
	for path, want := range map[string]any{
		"sections.2.title": "II. ĐIỀU TRỊ", "chunks.0.heading": "BẠI NÃO", "pending_blocks": 0.0, "report.can_submit": true,
	} {
		if got := outline.get(path); got != want {
			t.Errorf("%s is %v", path, got)
		}
	}
	a.publish(token, revision, models)
	a.publish(token, a.reviewed(token, "54/QĐ-BYT", "# VẸO CỔ", "Tập sớm."), models)

	library := a.send("GET", "/api/guidelines", token, nil).want(200)
	details := a.send("GET", fmt.Sprintf("/api/guidelines/%v", library.get("guidelines.0.id")), token, nil).want(200)
	if details.get("revisions.0.status") != "published" || details.get("revisions.0.embedded_chunks") != 1.0 {
		t.Errorf("got %s", details.Body)
	}
	passages := a.search(models, "first", "Trẻ bại não điều trị thế nào?")
	if len(passages) != 2 || passages[0].Heading != "BẠI NÃO" || passages[0].DocumentNumber != "3109/QĐ-BYT" || passages[0].FirstPage != 2 {
		t.Errorf("got %+v", passages)
	}
	// Vectors of another model can't be compared, but words still find the passage.
	if passages = a.search(models, "second", "kéo giãn gân gót"); len(passages) != 1 {
		t.Errorf("got %+v", passages)
	}
	a.work(models, "second")
	if passages = a.search(models, "second", "Trẻ bại não"); len(passages) != 2 {
		t.Errorf("a changed model did not embed the chunks again: %+v", passages)
	}
}

func TestOnlyASubmittedDraftIsApprovedAndItsBlocksAreFrozen(t *testing.T) {
	a := newApp(t)
	importer := a.with("guidelines.*")
	editor, reviewer := a.with("guidelines.view", "guidelines.edit"), a.with("guidelines.view", "guidelines.review")

	pending := a.draft(importer)
	a.send("POST", pending+"/submission", editor, nil).want(409)
	a.send("POST", pending+"/approval", reviewer, nil).want(409)
	// Without a level 1 heading there is no disease or technique to find.
	untitled := a.reviewed(importer, "54/QĐ-BYT", "## I. ĐẠI CƯƠNG", "Nội dung.")
	a.send("POST", untitled+"/submission", editor, nil).want(409)

	revision := a.reviewed(importer, "55/QĐ-BYT", palsy...)
	id := a.send("GET", revision, editor, nil).get("blocks.0.id").(string)
	edit := func(version int, status int) {
		t.Helper()
		a.send("PATCH", "/api/guideline-blocks/"+id, editor,
			M{"lock_version": version, "markdown": fmt.Sprintf("# BẠI NÃO %d", version), "status": "approved"}).want(status)
	}
	a.send("POST", revision+"/approval", reviewer, nil).want(409)
	a.send("POST", revision+"/submission", editor, nil).want(204)
	edit(1, 409)
	a.send("DELETE", revision+"/submission", editor, nil).want(204)
	a.send("POST", revision+"/submission", editor, nil).want(204)

	a.send("POST", revision+"/change-requests", reviewer, M{"note": "       "}).want(422)
	a.send("POST", revision+"/change-requests", editor, M{"note": "Thiếu trang"}).want(403)
	a.send("POST", revision+"/change-requests", reviewer, M{"note": "Thiếu trang"}).want(204)
	if note := a.send("GET", revision, editor, nil).get("revision.review_note"); note != "Thiếu trang" {
		t.Errorf("got %v", note)
	}
	edit(1, 200)

	a.send("POST", revision+"/submission", editor, nil).want(204)
	a.send("POST", revision+"/approval", reviewer, nil).want(204)
	edit(2, 409)
	a.send("POST", revision+"/publication", reviewer, nil).want(403)
	a.send("DELETE", revision+"/publication", reviewer, nil).want(403)
	a.send("DELETE", revision+"/approval", reviewer, nil).want(204)
	edit(2, 200)
	if n := a.db.GuidelineChunk.Query().CountX(context.Background()); n != 0 {
		t.Errorf("%d chunks are left from before", n)
	}
}

func TestANewRevisionTakesOverAndTheOldOneCanComeBack(t *testing.T) {
	a, models := newApp(t), fakeModels(t)
	token := a.with("guidelines.*")
	first := a.reviewed(token, "3109/QĐ-BYT", palsy...)
	a.publish(token, first, models)

	second := fmt.Sprintf("/api/guideline-revisions/%v", a.send("POST", first+"/clones", token, nil).want(201).get("revision.id"))
	block := a.send("GET", second, token, nil).want(200).get("blocks.1.id").(string)
	a.send("PATCH", "/api/guideline-blocks/"+block, token, M{"lock_version": 1, "markdown": "Bản sửa.", "status": "approved"}).want(200)
	a.publish(token, second, models)

	found := func(want string) {
		t.Helper()
		passages := a.search(models, "first", "Bại não")
		if want == "" && len(passages) == 0 {
			return
		}
		if len(passages) != 1 || !strings.Contains(passages[0].Content, want) {
			t.Errorf("got %+v, want %q", passages, want)
		}
	}
	found("Bản sửa.")
	a.send("POST", first+"/publication", token, nil).want(202)
	a.work(models, "first")
	found("Tổn thương não")
	a.send("DELETE", first+"/publication", token, nil).want(204)
	found("")
}

func TestReplacedGuidelinesAreNeverFound(t *testing.T) {
	a, models := newApp(t), fakeModels(t)
	token := a.with("guidelines.*")
	a.publish(token, a.reviewed(token, "54/QĐ-BYT", palsy...), models)
	if len(a.search(models, "first", "Bại não")) != 1 {
		t.Fatal("the published guideline was not found")
	}
	library := a.send("GET", "/api/guidelines", token, nil)
	replacement := decree("3553/QĐ-BYT", "2025-11-14")
	replacement["replaces"] = []any{library.get("guidelines.0.id")}
	a.send("POST", "/api/guidelines", token, replacement).want(201)
	if passages := a.search(models, "first", "Bại não"); len(passages) != 0 {
		t.Errorf("got %+v", passages)
	}
}

func TestARevisionThatCannotBeEmbeddedSaysSo(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.*")
	broken := httptest.NewServer(http.NotFoundHandler())
	defer broken.Close()
	revision := a.reviewed(token, "3109/QĐ-BYT", palsy...)
	a.publish(token, revision, broken.URL)
	shown := a.send("GET", revision, token, nil).want(200)
	if shown.get("revision.status") != "approved" || shown.get("revision.publishing") != false || shown.get("revision.publish_error") == nil {
		t.Errorf("got %s", shown.Body)
	}
}
