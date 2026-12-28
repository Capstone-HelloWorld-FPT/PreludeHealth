package internal_test

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/ent/permissionnode"
)

const (
	firstBlock  = "0193b5a0-0000-7000-8000-0000000000b1"
	secondBlock = "0193b5a0-0000-7000-8000-0000000000b2"
)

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

func decree(number, issued string) M {
	return M{"document_number": number, "title": "Hướng dẫn quy trình kỹ thuật", "kind": "procedure", "issued_on": issued}
}

func (a *app) guideline(token, number string) int {
	a.Helper()
	return int(a.send("POST", "/api/guidelines", token, decree(number, "2014-08-19")).want(201).get("guideline.id").(float64))
}

func (a *app) upload(token string, guideline int, key, pdf string) response {
	a.Helper()
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for name, value := range map[string]string{"import_key": key, "engine": "paddle", "page_count": "3"} {
		_ = w.WriteField(name, value)
	}
	part, _ := w.CreateFormFile("file", "qd.pdf")
	_, _ = part.Write([]byte(pdf))
	_ = w.Close()
	r := httptest.NewRequest("POST", fmt.Sprintf("/api/guidelines/%d/revisions", guideline), &form)
	r.Header.Set("Content-Type", w.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	a.handler.ServeHTTP(recorder, r)
	return response{recorder, a.T}
}

func block(id string, page int, markdown string) M {
	return M{
		"id": id, "page": page, "position": 0, "kind": "text", "bbox": []float64{0.1, 0.1, 0.9, 0.2},
		"raw_markdown": markdown, "markdown": markdown, "status": "pending", "continues_previous": nil,
	}
}

func (a *app) sendBlocks(token, revision string, blocks ...M) response {
	a.Helper()
	return a.send("POST", revision+"/blocks", token, M{"blocks": blocks})
}

// draft starts a guideline's draft with one block, and returns the revision's path.
func (a *app) draft(token string) string {
	a.Helper()
	started := a.upload(token, a.guideline(token, "3109/QĐ-BYT"), uuid.NewString(), "%PDF-1.4 one").want(201)
	path := fmt.Sprintf("/api/guideline-revisions/%v", started.get("revision.id"))
	a.sendBlocks(token, path, block(firstBlock, 1, "Kéo giãn gân gót")).want(204)
	return path
}

func TestAReplacementRetiresTheOldGuidelineOnceItTakesEffect(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.*")
	old := a.send("POST", "/api/guidelines", token, decree("54 /qđ-byt", "2014-01-06")).want(201)
	if old.get("guideline.document_number") != "54/QĐ-BYT" || old.get("guideline.effective_on") != "2014-01-06" {
		t.Errorf("got %s", old.Body)
	}
	replacement := decree("3553/QĐ-BYT", "2025-11-14")
	replacement["replaces"] = []any{old.get("guideline.id")}
	replacement["effective_on"] = "2999-01-01"
	replacement["amends"] = []any{}
	added := a.send("POST", "/api/guidelines", token, replacement).want(201)

	validity := func(want ...string) {
		t.Helper()
		library := a.send("GET", "/api/guidelines", token, nil).want(200)
		for i, v := range want {
			if got := library.get(fmt.Sprintf("guidelines.%d.validity", i)); got != v {
				t.Errorf("guideline %d is %v, want %s", i, got, v)
			}
		}
	}
	validity("upcoming", "in_force")
	replacement["effective_on"] = nil // As the Studio sends it when left empty.
	path := fmt.Sprintf("/api/guidelines/%v", added.get("guideline.id"))
	a.send("PUT", path, token, replacement).want(200)
	validity("in_force", "replaced")

	replacement["replaces"] = []any{added.get("guideline.id")}
	a.send("PUT", path, token, replacement).want(422)
	replacement["replaces"] = []any{999999}
	a.send("PUT", path, token, replacement).want(422)
	// The replaced one is still named, so it goes last.
	a.send("DELETE", fmt.Sprintf("/api/guidelines/%v", old.get("guideline.id")), token, nil).want(409)
	a.send("DELETE", path, token, nil).want(204)
	a.send("DELETE", fmt.Sprintf("/api/guidelines/%v", old.get("guideline.id")), token, nil).want(204)
	a.send("GET", path, token, nil).want(404)
}

func TestGuidelineMistakesAreReportedOnTheirField(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.*")
	first := decree("54/QĐ-BYT", "2014-01-06")
	a.send("POST", "/api/guidelines", token, first).want(201)
	// The ministry's numbering starts again every year.
	a.send("POST", "/api/guidelines", token, decree("54/QĐ-BYT", "2015-01-06")).want(201)

	early := decree("55/QĐ-BYT", "2014-01-06")
	early["effective_on"] = "2014-01-05"
	for _, c := range []struct {
		input M
		field string
	}{{first, "document_number"}, {decree("hello", "2014-01-06"), "document_number"}, {early, "effective_on"}} {
		res := a.send("POST", "/api/guidelines", token, c.input).want(422)
		if got := res.get("errors.0.location"); got != "body."+c.field {
			t.Errorf("got %v, want %s", got, c.field)
		}
	}
}

func TestALostConnectionCanBeRetriedWithoutDuplicates(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.*")
	id, key := a.guideline(token, "3109/QĐ-BYT"), uuid.NewString()

	var wg sync.WaitGroup
	started := make([]response, 4)
	for i := range started {
		wg.Go(func() { started[i] = a.upload(token, id, key, "%PDF-1.4 one").want(201) })
	}
	wg.Wait()
	for _, again := range started[1:] {
		if again.get("revision.id") != started[0].get("revision.id") {
			t.Error("a retry started another draft")
		}
	}
	path := fmt.Sprintf("/api/guideline-revisions/%v", started[0].get("revision.id"))

	a.sendBlocks(token, path, block(firstBlock, 1, "Đại cương")).want(204)
	a.sendBlocks(token, path, block(firstBlock, 1, "Đại cương")).want(204)
	picture := block(secondBlock, 2, "")
	picture["kind"] = "image"
	a.sendBlocks(token, path, picture).want(204)

	shown := a.send("GET", path, token, nil).want(200)
	if blocks := shown.get("blocks").([]any); len(blocks) != 2 {
		t.Errorf("%d blocks", len(blocks))
	}
	file := a.send("GET", fmt.Sprintf("/api/guideline-files/%v", shown.get("file.id")), token, nil).want(200)
	if file.Body.String() != "%PDF-1.4 one" || file.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("got %q", file.Body)
	}
	library := a.send("GET", "/api/guidelines", token, nil)
	if library.get("guidelines.0.draft.blocks") != 2.0 || library.get("guidelines.0.draft.approved") != 0.0 {
		t.Errorf("got %s", library.Body)
	}
}

func TestTwoAdminsShareOneDraftInsteadOfMakingTwo(t *testing.T) {
	a := newApp(t)
	token, other := a.with("guidelines.*"), a.with("guidelines.*")
	id, another := a.guideline(token, "3109/QĐ-BYT"), a.guideline(token, "54/QĐ-BYT")

	started := a.upload(token, id, uuid.NewString(), "%PDF-1.4 one").want(201)
	path := fmt.Sprintf("/api/guideline-revisions/%v", started.get("revision.id"))
	a.upload(other, id, uuid.NewString(), "%PDF-1.4 one").want(409)
	// The same PDF under another decree is a mistake, not a second import.
	a.upload(other, another, uuid.NewString(), "%PDF-1.4 one").want(422)
	a.upload(other, another, uuid.NewString(), "not a pdf").want(422)
	a.upload(other, 999999, uuid.NewString(), "%PDF-1.4 two").want(404)

	a.sendBlocks(token, path, block(firstBlock, 1, "Đại cương")).want(204)
	a.sendBlocks(other, path, block(secondBlock, 1, "Đại cương")).want(409)
	a.sendBlocks(other, path, block(secondBlock, 4, "Ngoài tài liệu")).want(422)

	// Discarding makes room for a new import, even of the same PDF.
	a.send("DELETE", path, other, nil).want(204)
	if again := a.upload(other, id, uuid.NewString(), "%PDF-1.4 one").want(201); again.get("revision.number") != 2.0 {
		t.Errorf("got %s", again.Body)
	}
	a.sendBlocks(token, path, block(secondBlock, 2, "Chỉ định")).want(409)
}

func TestAChangeBasedOnAnOldVersionIsRefused(t *testing.T) {
	a := newApp(t)
	token, other := a.with("guidelines.*"), a.with("guidelines.*")
	a.draft(token)
	path := "/api/guideline-blocks/" + firstBlock

	saved := a.send("PATCH", path, token, M{"lock_version": 1, "status": "approved"}).want(200)
	if saved.get("block.status") != "approved" || saved.get("block.lock_version") != 2.0 {
		t.Errorf("got %s", saved.Body)
	}
	stale := a.send("PATCH", path, other, M{"lock_version": 1, "markdown": "Ghi đè"}).want(409)
	if stale.get("block.markdown") != "Kéo giãn gân gót" || stale.get("block.lock_version") != 2.0 {
		t.Errorf("got %s", stale.Body)
	}
	// Corrected text has not been approved yet, whoever approved the old one.
	saved = a.send("PATCH", path, other, M{"lock_version": 2, "markdown": "Kéo giãn 2 lần/ngày"}).want(200)
	if saved.get("block.status") != "pending" || saved.get("block.reviewed_by") != nil {
		t.Errorf("got %s", saved.Body)
	}
	a.send("PATCH", path, other, M{"lock_version": 3, "status": "approved"}).want(200)
	a.send("PATCH", path, other, M{"lock_version": 4, "markdown": " ", "status": "approved"}).want(422)

	ctx := context.Background()
	if n := a.db.GuidelineBlockEdit.Query().CountX(ctx); n != 3 {
		t.Errorf("%d edits", n)
	}
	if b := a.db.GuidelineBlock.Query().OnlyX(ctx); b.RawMarkdown != "Kéo giãn gân gót" {
		t.Errorf("the extracted text changed to %q", b.RawMarkdown)
	}
}

func TestTheStudioFetchesOnlyWhatChanged(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.*")
	path := a.draft(token)
	since := a.send("GET", path+"/blocks", token, nil).want(200).get("server_time").(string)
	if !strings.HasSuffix(since, "Z") {
		t.Errorf("%s would not survive a URL", since)
	}
	if n := len(a.send("GET", path+"/blocks?updated_after="+since, token, nil).want(200).get("blocks").([]any)); n != 0 {
		t.Errorf("%d blocks changed", n)
	}
	a.send("PATCH", "/api/guideline-blocks/"+firstBlock, token, M{"lock_version": 1, "stitch_mode": "split"}).want(200)
	changed := a.send("GET", path+"/blocks?updated_after="+url.QueryEscape(since), token, nil).want(200)
	if changed.get("blocks.0.continues_previous") != false {
		t.Errorf("got %s", changed.Body)
	}
}

func TestEachGuidelineStepNeedsItsPermission(t *testing.T) {
	a := newApp(t)
	importer, viewer, editor := a.with("guidelines.import"), a.with("guidelines.view"), a.with("guidelines.edit")
	path := a.draft(importer)
	blockPath := "/api/guideline-blocks/" + firstBlock

	a.send("POST", "/api/guidelines", viewer, decree("54/QĐ-BYT", "2014-01-06")).want(403)
	a.upload(viewer, 1, uuid.NewString(), "%PDF-1.4 one").want(403)
	a.send("GET", "/api/guidelines", a.with(), nil).want(403)
	approved := block(secondBlock, 2, "Chỉ định")
	approved["status"] = "approved"
	a.sendBlocks(importer, path, approved).want(403)
	a.send("PATCH", blockPath, viewer, M{"lock_version": 1, "markdown": "Sửa"}).want(403)
	a.send("DELETE", path, viewer, nil).want(403)

	saved := a.send("PATCH", blockPath, editor, M{"lock_version": 1, "status": "approved", "stitch_mode": "merge"}).want(200)
	if saved.get("block.continues_previous") != true {
		t.Errorf("got %s", saved.Body)
	}
	a.send("POST", path+"/claims", editor, M{"first_page": 1, "last_page": 1}).want(200)
	claims := a.send("POST", path+"/claims", editor, M{"first_page": 1, "last_page": 2}).want(200)
	if n := len(claims.get("claims").([]any)); n != 1 || claims.get("claims.0.last_page") != 2.0 {
		t.Errorf("got %s", claims.Body)
	}
	a.send("POST", path+"/claims", editor, M{"first_page": 2, "last_page": 9}).want(422)
	if seen := a.send("GET", path+"/blocks", viewer, nil).want(200); seen.get("claims.0.user_name") != "An Nguyen" {
		t.Errorf("got %s", seen.Body)
	}
	a.send("DELETE", path+"/claims", editor, nil).want(204)
	if blank := a.send("PUT", path+"/blank-pages", editor, M{"blank_pages": []int{3, 3}}).want(200); len(blank.get("blank_pages").([]any)) != 1 {
		t.Errorf("got %s", blank.Body)
	}
	a.send("PUT", path+"/blank-pages", editor, M{"blank_pages": []int{4}}).want(422)
}

func TestAPublishedRevisionBecomesANewDraftWithItsBlocks(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.*")
	path := a.draft(token)
	a.send("POST", path+"/clones", token, nil).want(409)
	a.db.GuidelineRevision.Update().SetStatus(guidelinerevision.StatusPublished).SetPublishedAt(time.Now()).ExecX(context.Background())

	cloned := a.send("POST", path+"/clones", token, nil).want(201)
	a.send("POST", path+"/clones", token, nil).want(409)
	opened := a.send("GET", fmt.Sprintf("/api/guideline-revisions/%v", cloned.get("revision.id")), token, nil).want(200)
	if opened.get("blocks.0.markdown") != "Kéo giãn gân gót" || opened.get("blocks.0.id") == firstBlock || opened.get("revision.number") != 2.0 {
		t.Errorf("got %s", opened.Body)
	}
	library := a.send("GET", "/api/guidelines", token, nil).want(200)
	if library.get("guidelines.0.published") != true || library.get("guidelines.0.draft.status") != "draft" {
		t.Errorf("got %s", library.Body)
	}
}

// The database holds these whichever client writes.
func TestTheDatabaseRefusesMalformedGuidelines(t *testing.T) {
	a := newApp(t)
	token := a.with("guidelines.*")
	a.draft(token)
	for _, statement := range []string{
		"UPDATE guidelines SET document_number = '5/QĐ-BYT'",
		"UPDATE guidelines SET issued_year = 2000",
		"UPDATE guidelines SET effective_on = issued_on - 1",
		"UPDATE guideline_blocks SET markdown = 'Ngƣời bệnh'",
		"UPDATE guideline_blocks SET markdown = U&'be\\0323\\0302nh'",
		"UPDATE guideline_blocks SET status = 'approved'",
		"UPDATE guideline_revisions SET status = 'published'",
		"INSERT INTO guideline_revisions (guideline_id, guideline_file_id, number, import_key, engine, blank_pages, created_at, updated_at) " +
			"SELECT guideline_id, guideline_file_id, 2, gen_random_uuid(), engine, '[]', now(), now() FROM guideline_revisions",
	} {
		if _, err := a.sql.Exec(statement); err == nil {
			t.Errorf("%s was accepted", statement)
		}
	}
}
