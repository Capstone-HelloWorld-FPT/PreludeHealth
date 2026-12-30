package api_test

import (
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/datarequest"
)

func ack(plan, handler string) M {
	return M{"plan": plan, "handler": handler, "needs_outside_party": false, "told_via": "app"}
}

func passedOn(about, handler string) M {
	return M{"about": about, "handler": handler, "reason": "Ghi nhầm phần dữ liệu"}
}

func (d *dataDesk) request(id uuid.UUID) *ent.DataRequest { return d.db.DataRequest.GetX(ctx, id) }

func (t *treated) closeEpisode() {
	t.db.TreatmentEpisode.UpdateOneID(t.episode).SetStatus("discharged").ExecX(ctx)
	t.db.Assignment.Update().Where(assignment.EpisodeIDEQ(t.episode)).SetEndedAt(t.clinic.Now()).ExecX(ctx)
}

func TestAcknowledgingTellsHowItWillBeDoneAndByWhen(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("correct", "administrative"))
	path := dataRequestPath(id, "/acknowledgement")

	d.get(d.reception, dataRequestPath(id, "")).want(200).has("data_request.actions", 4)
	d.put(d.reception, path, ack("", "reception")).want(422)
	d.put(d.reception, path, ack("Đối chiếu giấy tờ rồi sửa", "main_doctor")).want(422)
	d.put(p.account, path, ack("Tự làm", "reception")).want(403)
	d.put(d.head, path, ack("Không phải việc của Trưởng khoa", "reception")).want(403)
	d.put(d.reception, path, ack("Đối chiếu giấy tờ rồi sửa", "reception")).want(204)

	d.get(p.account, "/api/me/data-requests").want(200).is("data_requests.0.status", "in_progress").
		is("data_requests.0.details.plan", "Đối chiếu giấy tờ rồi sửa").is("data_requests.0.details.acknowledged_via", "app").
		has("data_requests.0.actions", 0)
	d.check(d.hears(p.account, "data_request.acknowledged") == 1, "the requester wasn't told once")
	d.check(d.logged("data_request.acknowledged") == 1, "not logged once")
}

func TestAnotherPartyMovesTheDeadlineOnlyWhileItIsAhead(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	erase := d.sent(p.account, p.asks("erase", "files"))
	late := d.sent(p.account, p.asks("access", "files"))

	d.ahead = 5 * 24 * hours
	body := ack("Nhờ nhà cung cấp máy chủ xóa", "admin")
	body["needs_outside_party"] = true
	d.put(d.admin, dataRequestPath(erase, "/acknowledgement"), body).want(204)
	d.get(p.account, "/api/me/data-requests").want(200).is("data_requests.1.due_on", d.dayIn(25)).
		is("data_requests.1.needs_outside_party", true).is("data_requests.1.extended_due_on", nil)
	d.put(d.admin, dataRequestPath(erase, "/acknowledgement"), ack("Đã nhờ xong một phần", "admin")).want(204)
	d.check(d.request(erase).NeedsOutsideParty, "the longer deadline was taken back")

	d.ahead = 11 * 24 * hours
	d.put(d.admin, dataRequestPath(late, "/acknowledgement"), body).refused("overdue")
	d.check(d.request(late).Status == datarequest.StatusReceived, "a refused step changed the request")
	d.put(d.admin, dataRequestPath(late, "/acknowledgement"), ack("Trả lời ngay", "admin")).want(204)
}

func TestTheAdministratorOnlySendsAFixedLineForAClinicalRequest(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("correct", "clinical"))
	path := dataRequestPath(id, "/acknowledgement")

	d.put(d.reception, path, ack("", "main_doctor")).want(403)
	d.put(d.admin, path, ack("Tôi đoán là thế này", "main_doctor")).want(422)
	d.put(d.admin, dataRequestPath(id, "/handler"), passedOn("administrative", "reception")).want(403)
	d.put(d.admin, path, ack("", "main_doctor")).want(204)
	d.check(*d.request(id).Plan == "Bác sĩ chính sẽ xử lý trong hạn.", "not the fixed line")
	d.get(d.admin, dataRequestPath(id, "")).want(200).quotesNothing().has("data_request.actions", 0)

	d.put(p.doctor, path, ack("Khám lại rồi thêm phiên bản mới", "main_doctor")).want(204)
	d.put(d.admin, path, ack("", "main_doctor")).want(204)
	d.check(*d.request(id).Plan == "Khám lại rồi thêm phiên bản mới", "the doctor's plan was lost")
}

func TestOnlyTheMainDoctorOfThePatientHandlesTheClinicalPart(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("correct", "clinical"))
	path := dataRequestPath(id, "/acknowledgement")
	other := d.doctor()

	d.put(other, path, ack("Không phải người bệnh của tôi", "main_doctor")).want(403)
	d.put(d.head, path, ack("Người bệnh còn bác sĩ chính", "main_doctor")).want(403)

	d.db.Assignment.Update().Where(assignment.EpisodeIDEQ(p.episode)).SetEndedAt(d.clinic.Now()).ExecX(ctx)
	d.db.Assignment.Create().SetEpisodeID(p.episode).SetDoctorID(other.id).SetCreatedBy(other.id).ExecX(ctx)
	d.put(p.doctor, path, ack("Tôi không còn phụ trách", "main_doctor")).want(403)
	d.put(other, path, ack("Khám lại", "main_doctor")).want(204)
	d.get(p.doctor, dataRequestPath(id, "")).want(403)
}

func TestTheHeadHandlesTheClinicalPartOfAClosedEpisode(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	p.closeEpisode()
	id := d.sent(p.account, p.asks("correct", "clinical"))

	d.check(d.hears(d.head, "data_request.assigned") == 1, "the Trưởng khoa wasn't told")
	d.check(d.hears(p.doctor, "data_request.assigned") == 0, "a doctor who no longer treats was told")
	d.put(p.doctor, dataRequestPath(id, "/acknowledgement"), ack("Đã hết phụ trách", "main_doctor")).want(403)
	d.put(d.head, dataRequestPath(id, "/acknowledgement"), ack("Trả lời bằng văn bản kèm hồ sơ", "main_doctor")).want(204)
}

func TestPassingARequestOnSaysWhatItIsAboutAndTellsTheNewOnes(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("correct", "administrative"))
	path := dataRequestPath(id, "/handler")

	d.put(d.head, path, passedOn("clinical", "main_doctor")).want(403)
	d.put(d.reception, path, passedOn("account", "admin")).want(422)
	d.put(d.reception, path, passedOn("clinical", "reception")).want(422)
	empty := passedOn("clinical", "main_doctor")
	empty["reason"] = " "
	d.put(d.reception, path, empty).want(422)
	d.put(d.reception, path, passedOn("clinical", "main_doctor")).want(204)

	d.check(d.hears(p.doctor, "data_request.assigned") == 1, "the doctor wasn't told once")
	d.check(d.logged("data_request.reassigned") == 1, "not logged once")
	d.get(d.reception, dataRequestPath(id, "")).want(200).quotesNothing().is("data_request.handler", "main_doctor")
	d.put(d.reception, path, passedOn("administrative", "reception")).want(403)
	d.put(p.doctor, path, passedOn("administrative", "reception")).want(204)
	d.get(d.reception, dataRequestPath(id, "")).want(200).
		is("data_request.details.handler_reason", "Ghi nhầm phần dữ liệu")
	d.get(p.account, "/api/me/data-requests").want(200).
		is("data_requests.0.details.handler_reason", "Ghi nhầm phần dữ liệu")

	d.breakLog()
	d.put(d.reception, path, passedOn("administrative", "admin")).want(500)
	d.check(d.request(id).Handler == datarequest.HandlerReception, "changed without a log entry")
}
