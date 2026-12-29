package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/api"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/rbac"
)

const dataRequestAnswer = "Câu trả lời mẫu"

func answeredAs(outcome string, erase ...string) M {
	body := M{"outcome": outcome, "answer": dataRequestAnswer, "told_via": "app"}
	if len(erase) > 0 {
		body["erase"] = erase
	}
	return body
}

func extendedTo(day, reason string) M {
	return M{"new_due_on": day, "reason": reason, "told_via": "app"}
}

func (d *dataDesk) withAvatarToErase(cfg config.Config) (person, string, string) {
	d.Helper()
	owner := d.person()
	key := "avatars/" + itoa(owner.id) + "/mau.webp"
	d.noError(api.PrivateBucket(cfg).Put(ctx, key, "image/webp", strings.NewReader("anh"), 3))
	d.db.Account.UpdateOneID(owner.id).SetAvatarPath(key).ExecX(ctx)
	id := d.sent(owner, asksAboutAccount("erase", "files"))
	return owner, key, dataRequestPath(id, "/answer")
}

func (d *dataDesk) avatarOf(who person) string {
	if path := d.db.Account.GetX(ctx, who.id).AvatarPath; path != nil {
		return *path
	}
	return ""
}

func (d *dataDesk) isStored(cfg config.Config, key string) bool {
	content, _, err := api.PrivateBucket(cfg).Open(ctx, key)
	if err != nil {
		return false
	}
	_ = content.Close()
	return true
}

func TestADeadlineIsExtendedOnceWithinTheLimitAndBeforeItPasses(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("access", "files"))
	late := d.sent(p.account, p.asks("access", "files"))
	path := dataRequestPath(id, "/extension")

	d.get(d.admin, dataRequestPath(id, "")).want(200).is("data_request.extendable_until", d.dayIn(20))
	d.put(d.reception, path, extendedTo(d.dayIn(20), "Cần tìm thêm tệp")).want(403)
	d.put(d.admin, path, extendedTo(d.dayIn(20), "  ")).want(422)
	d.put(d.admin, path, extendedTo(d.dayIn(10), "Cần tìm thêm tệp")).want(422)
	d.put(d.admin, path, extendedTo(d.dayIn(21), "Cần tìm thêm tệp")).want(422)
	d.put(d.admin, path, extendedTo(d.dayIn(20), "Cần tìm thêm tệp")).want(204)
	d.put(d.admin, path, extendedTo(d.dayIn(19), "Lý do khác")).refused("already_extended")

	d.get(p.account, "/api/me/data-requests").want(200).is("data_requests.1.due_on", d.dayIn(10)).
		is("data_requests.1.extended_due_on", d.dayIn(20)).is("data_requests.1.status", "received").
		is("data_requests.1.details.extension_reason", "Cần tìm thêm tệp")
	d.check(d.hears(p.account, "data_request.extended") == 1, "the requester wasn't told once")
	d.check(d.logged("data_request.extended") == 1, "not logged once")
	d.put(d.admin, dataRequestPath(id, "/acknowledgement"), ack("Tìm thêm tệp", "admin")).want(204)
	d.ahead = 11 * 24 * hours
	d.get(d.admin, dataRequestPath(id, "")).want(200).is("data_request.is_overdue", false)

	d.get(d.admin, dataRequestPath(late, "")).want(200).is("data_request.is_overdue", true).
		is("data_request.extendable_until", nil)
	d.put(d.admin, dataRequestPath(late, "/extension"), extendedTo(d.dayIn(5), "Muộn rồi")).refused("overdue")
}

func TestTwoExtensionsAtOnceMakeOne(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	path := dataRequestPath(d.sent(p.account, p.asks("erase", "files")), "/extension")
	other := d.person(rbac.DataRequestsManage)

	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, who := range []person{d.admin, other} {
		wg.Go(func() {
			codes[i] = d.send("PUT", path, who.token, extendedTo(d.dayIn(30+i), "Cần thêm thời gian")).Code
		})
	}
	wg.Wait()

	d.check(codes[0]+codes[1] == 204+409, "not one extension and one refusal")
	d.check(d.logged("data_request.extended") == 1, "not one log entry")
}

func TestAnErasureSaysWhatStaysAndKeepsEveryRecord(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("erase", "files"))
	path := dataRequestPath(id, "/answer")
	d.get(d.admin, dataRequestPath(id, "")).want(200).has("data_request.details.kept", 3).
		has("data_request.details.erasable", 0).is("data_request.details.kept.0.code", "medical_record")

	records := d.db.ClinicalRecord.Query().CountX(ctx)
	logs := d.db.AccessLog.Query().CountX(ctx)
	d.put(d.admin, path, answeredAs("done")).want(422)
	d.put(d.admin, path, answeredAs("partly_done", "avatar")).want(422)
	d.put(d.admin, path, answeredAs("refused", "avatar")).want(422)
	d.put(d.admin, path, answeredAs("partly_done")).want(204)

	d.get(p.account, "/api/me/data-requests").want(200).is("data_requests.0.status", "answered").
		is("data_requests.0.details.outcome", "partly_done").is("data_requests.0.details.answer", dataRequestAnswer).
		has("data_requests.0.details.kept", 3).has("data_requests.0.details.erased", 0).
		is("data_requests.0.details.acknowledged_via", "app").has("data_requests.0.actions", 0)
	d.check(d.db.ClinicalRecord.Query().CountX(ctx) == records && records > 0, "a clinical record is gone")
	d.check(d.db.AccessLog.Query().CountX(ctx) > logs, "the access log shrank")
	d.check(d.hears(p.account, "data_request.answered") == 1, "the requester wasn't told once")
	d.check(d.logged("data_request.answered") == 1, "not logged once")
	d.put(d.admin, path, answeredAs("refused")).refused("already_answered")
	d.put(d.admin, dataRequestPath(id, "/extension"), extendedTo(d.dayIn(30), "Muộn")).refused("already_answered")
}

func TestOnlyAnErasureErasesAndOnlyTheAvatar(t *testing.T) {
	var cfg config.Config
	d := newDataDesk(t, func(c *config.Config) { cfg = *c })
	owner, key, path := d.withAvatarToErase(cfg)
	handler := d.person(rbac.DataRequestsManage)
	d.get(handler, strings.TrimSuffix(path, "/answer")).want(200).has("data_request.details.erasable", 1).
		has("data_request.details.kept", 1).is("data_request.details.kept.0.code", "login_log")

	d.put(d.reception, path, answeredAs("partly_done", "avatar")).want(403)
	d.put(handler, path, M{"outcome": "partly_done", "answer": " ", "told_via": "app"}).want(422)
	other := dataRequestPath(d.sent(owner, asksAboutAccount("access", "files")), "/answer")
	d.put(handler, other, answeredAs("done", "avatar")).want(422)
	d.check(d.avatarOf(owner) == key && d.isStored(cfg, key), "a refused answer erased the picture")

	d.put(handler, path, answeredAs("partly_done", "avatar")).want(204)
	d.check(d.avatarOf(owner) == "" && !d.isStored(cfg, key), "the picture is still there")
	d.check(d.logged("profile.avatar_removed") == 1, "not logged once")
	d.get(owner, "/api/me/data-requests").want(200).has("data_requests.1.details.erased", 1).
		is("data_requests.1.details.erased.0", "avatar")
}

func TestAPictureThatCannotBeDeletedDoesNotStopTheAnswer(t *testing.T) {
	bucketRefusingDeletes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(bucketRefusingDeletes.Close)
	var cfg config.Config
	d := newDataDesk(t, func(c *config.Config) { c.S3Endpoint = bucketRefusingDeletes.URL; cfg = *c })
	owner, _, path := d.withAvatarToErase(cfg)

	d.put(d.admin, path, answeredAs("partly_done", "avatar")).want(204)
	d.check(d.avatarOf(owner) == "", "the account still points at the picture")
}

func TestADataAnswerThatCannotBeLoggedKeepsThePicture(t *testing.T) {
	var cfg config.Config
	d := newDataDesk(t, func(c *config.Config) { cfg = *c })
	owner, key, path := d.withAvatarToErase(cfg)
	d.breakLog()

	d.put(d.admin, path, answeredAs("partly_done", "avatar")).want(500)
	d.check(d.avatarOf(owner) == key && d.isStored(cfg, key), "the picture was erased")
	d.check(d.db.DataRequest.Query().OnlyX(ctx).AnsweredAt == nil, "the answer was stored")
}

func TestTwoAnswersAtOnceMakeOne(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	path := dataRequestPath(d.sent(p.account, p.asks("access", "files")), "/answer")
	other := d.person(rbac.DataRequestsManage)

	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, who := range []person{d.admin, other} {
		wg.Go(func() { codes[i] = d.send("PUT", path, who.token, answeredAs("done")).Code })
	}
	wg.Wait()

	d.check(codes[0]+codes[1] == 204+409, "not one answer and one refusal")
	d.check(d.logged("data_request.answered") == 1, "not one log entry")
}

func TestTheDeskNeverSeesTheAnswerOfAClinicalRequest(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("access", "clinical"))
	path := dataRequestPath(id, "/answer")

	d.put(d.admin, path, answeredAs("done")).want(403)
	d.put(d.reception, path, answeredAs("done")).want(403)
	d.put(p.doctor, path, answeredAs("done")).want(204)
	for _, desk := range []person{d.admin, d.reception} {
		d.get(desk, dataRequestPath(id, "")).want(200).quotesNothing(dataRequestAnswer).has("data_request.actions", 0)
		d.get(desk, "/api/data-requests").want(200).quotesNothing(dataRequestAnswer)
	}
	d.get(d.head, dataRequestPath(id, "")).want(200).is("data_request.details.answer", dataRequestAnswer)
}

func TestRemovingYourOwnAvatarStillWorks(t *testing.T) {
	var cfg config.Config
	d := newDataDesk(t, func(c *config.Config) { cfg = *c })
	owner, key, _ := d.withAvatarToErase(cfg)

	d.delete(owner, "/api/profile/avatar").want(204)
	d.check(d.avatarOf(owner) == "" && !d.isStored(cfg, key), "the picture is still there")
	d.check(d.logged("profile.avatar_removed") == 1, "not logged once")
}

func TestARepresentativeWhoseRoleEndedReadsNoAnswerAnyMore(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	guardian := p.represents(representative.KindLegal, representative.PaperKindCourtDecision)
	id := d.sent(guardian, p.asks("access", "clinical"))
	d.put(p.doctor, dataRequestPath(id, "/answer"), answeredAs("done")).want(204)
	d.get(guardian, "/api/me/data-requests").want(200).
		is("data_requests.0.details.answer", answeredAs("done")["answer"])

	d.db.Representative.Update().SetEndedAt(d.clinic.Now()).ExecX(ctx)

	d.get(guardian, "/api/me/data-requests").want(200).is("data_requests.0.details", nil)
}
