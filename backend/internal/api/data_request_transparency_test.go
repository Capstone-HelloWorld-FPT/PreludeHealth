package api_test

import (
	"testing"

	"preludehealth/backend/ent/assignment"
)

func TestARequesterReadsWhyTheirRequestWasPassedOn(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("access", "administrative"))
	d.named(d.reception, "Lan")

	d.put(d.reception, dataRequestPath(id, "/handler"), M{
		"about": "administrative", "handler": "admin", "reason": "Cần Quản trị mở tài khoản",
	}).want(204)

	d.get(p.account, "/api/me/data-requests").want(200).
		is("data_requests.0.details.handler_role", "admin").
		is("data_requests.0.details.handler_reason", "Cần Quản trị mở tài khoản").
		is("data_requests.0.details.handler_changed_by", "Lan Phạm")

	d.db.DataRequest.UpdateOneID(id).SetIsHandlerReasonShared(false).ExecX(ctx)
	mine := d.get(p.account, "/api/me/data-requests").want(200).
		is("data_requests.0.details.handler_reason", nil)
	d.check(mine.get("data_requests.0.details.handler_changed_at") != nil, "not told that it was passed on")
	d.get(d.admin, dataRequestPath(id, "")).want(200).
		is("data_request.details.handler_reason", "Cần Quản trị mở tài khoản")
}

func TestAReasonDoesNotOutliveTheMoveItExplained(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("access", "administrative"))
	d.put(d.reception, dataRequestPath(id, "/handler"), M{
		"about": "administrative", "handler": "admin", "reason": "Cần Quản trị mở tài khoản",
	}).want(204)

	d.put(d.admin, dataRequestPath(id, "/acknowledgement"), ack("Lễ tân sẽ in bản sao", "reception")).
		want(204)

	d.get(p.account, "/api/me/data-requests").want(200).
		is("data_requests.0.details.handler_role", "reception").
		is("data_requests.0.details.handler_reason", nil)
}

func TestARequesterSeesWhoDidWhatAndWhen(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	id := d.sent(p.account, p.asks("access", "clinical"))
	d.named(p.doctor, "Khánh")

	d.get(p.account, "/api/me/data-requests").want(200).
		is("data_requests.0.details.handler_role", "main_doctor").
		is("data_requests.0.details.acknowledged_by", nil).
		is("data_requests.0.details.extended_at", nil)

	d.put(p.doctor, dataRequestPath(id, "/acknowledgement"), ack("Tôi sẽ in", "main_doctor")).
		want(204)
	d.put(p.doctor, dataRequestPath(id, "/extension"), M{
		"new_due_on": d.dayIn(15), "reason": "Hồ sơ nhiều", "told_via": "app",
	}).want(204)
	d.put(p.doctor, dataRequestPath(id, "/answer"), M{
		"outcome": "done", "answer": "Đã đưa bản sao", "told_via": "app",
	}).want(204)

	shown := d.get(p.account, "/api/me/data-requests").want(200).
		is("data_requests.0.details.acknowledged_by", "Khánh Phạm").
		is("data_requests.0.details.answered_by", "Khánh Phạm")
	d.check(shown.get("data_requests.0.details.extended_at") != nil, "no time for the new date")
	d.check(shown.get("data_requests.0.details.sent_at") != nil, "no time for the sending")
}

func TestARequesterIsToldTheHeadHandlesItWithoutAMainDoctor(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	d.sent(p.account, p.asks("access", "clinical"))
	d.takeAwayPermissions(p.doctor)

	d.get(p.account, "/api/me/data-requests").want(200).is("data_requests.0.details.handler_role", "head")
}

func TestTheMainDoctorIsNamedWhileTheRequestIsTheirs(t *testing.T) {
	d := newDataDesk(t)
	p := d.deciding()
	d.named(p.doctor, "Minh")
	id := d.sent(p.account, p.asks("access", "clinical"))
	mine := func() response { return d.get(p.account, "/api/me/data-requests").want(200) }

	mine().is("data_requests.0.details.main_doctor", "Minh Phạm")
	d.get(p.account, "/api/me/data-requests/options").want(200).is("patients.0.main_doctor", "Minh Phạm")

	other := d.doctor()
	d.named(other, "Khánh")
	d.db.Assignment.Update().Where(assignment.EpisodeIDEQ(p.episode)).SetEndedAt(d.clinic.Now()).ExecX(ctx)
	d.db.Assignment.Create().SetEpisodeID(p.episode).SetDoctorID(other.id).SetCreatedBy(other.id).ExecX(ctx)
	mine().is("data_requests.0.details.main_doctor", "Khánh Phạm")

	d.put(other, dataRequestPath(id, "/handler"), passedOn("administrative", "admin")).want(204)
	mine().is("data_requests.0.details.main_doctor", nil)
}

func TestASenderLearnsTheDeadlinesBeforeSending(t *testing.T) {
	d := newDataDesk(t)

	d.get(d.person(), "/api/me/data-requests/options").want(200).
		is("acknowledge_working_days", 2).
		has("allowances", 6).
		is("allowances.0.kind", "access").
		is("allowances.0.answer_days", 10).
		is("allowances.0.answer_days_with_outside_party", 15).
		is("allowances.0.extension_days", 10)
}
