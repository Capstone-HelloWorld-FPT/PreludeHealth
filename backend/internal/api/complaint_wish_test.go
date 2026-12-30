package api_test

import (
	"strings"
	"testing"
)

func TestTheSenderChoosesHowToBeAnswered(t *testing.T) {
	d := newComplaintsDesk(t)
	sender := d.person()
	d.db.Patient.Create().SetFirstName("Hòa").SetLastName("Lê").SetAccountID(sender.id).SetPhone("0900111222").
		SetCreatedBy(d.reception.id).ExecX(ctx)

	call := inApp("clinical", false)
	call["wanted_via"] = "phone"
	d.post(sender, "/api/me/complaints", call).want(422)
	call["wanted_contact"] = "12"
	d.post(sender, "/api/me/complaints", call).want(422)
	call["wanted_contact"] = "0912 345 678"
	id := d.post(sender, "/api/me/complaints", call).want(201).is("complaint.details.wanted_via", "phone").
		is("complaint.details.wanted_contact", "0912 345 678").id("complaint.id")
	d.get(sender, "/api/me/complaints").want(200).is("known_phone", "0900111222")

	atCounter := d.atCounter("clinical", false)
	atCounter["wanted_via"] = "app"
	d.post(d.reception, "/api/complaints", atCounter).want(422)
	reduced := d.get(d.reception, complaintPath(id, "")).want(200)
	d.check(!strings.Contains(reduced.Body.String(), "0912"), "the reception reads the number of a clinical complaint")

	otherWay := M{"answer": "Phòng khám đã xem lại", "told_via": "app"}
	d.put(d.head, complaintPath(id, "/answer"), otherWay).want(422)
	otherWay["other_via_reason"] = "Gọi nhiều lần không được"
	d.put(d.head, complaintPath(id, "/answer"), otherWay).want(204)
	d.get(sender, "/api/me/complaints").want(200).
		is("complaints.0.details.other_via_reason", "Gọi nhiều lần không được")
	for _, notice := range d.db.Notification.Query().AllX(ctx) {
		d.check(!strings.Contains(notice.Title+notice.Body, "0912"), "a notice carries the number")
	}
}
