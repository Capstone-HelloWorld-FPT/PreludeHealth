package api_test

import (
	"context"
	"testing"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/notification"
	"preludehealth/backend/internal/features/datarequests"
	"preludehealth/backend/internal/platform/care"
)

type everyDayWorks struct{}

func (everyDayWorks) Between(context.Context, *ent.Client, care.DeadlineKind, time.Time, time.Time) ([]time.Time, error) {
	return nil, nil
}

func (d *dataDesk) remindTwiceOn(day int) {
	d.Helper()
	d.ahead = time.Duration(day) * 24 * hours
	job := &datarequests.Feature{Clinic: d.clinic}
	d.noError(job.Remind(ctx))
	d.noError(job.Remind(ctx))
}

func TestLateDataRequestsAreRemindedOnceAtEachStep(t *testing.T) {
	d := newDataDesk(t)
	d.clinic.DaysOff = everyDayWorks{}
	p := d.deciding()
	d.sent(p.account, p.asks("access", "administrative"))
	heard := func(day, want int) {
		d.Helper()
		d.remindTwiceOn(day)
		for _, who := range []person{d.reception, d.admin} {
			if got := d.hears(who, "data_request.deadline"); got != want {
				d.Fatalf("on day %d heard %d times, want %d", day, got, want)
			}
		}
	}

	heard(1, 0)
	heard(2, 1)
	heard(3, 2)
	heard(7, 2)
	heard(8, 3)
	heard(10, 3)
	heard(11, 4)
	heard(30, 4)
	d.check(d.hears(d.head, "data_request.deadline") == 0, "told somebody who has no part in it")
	d.check(d.hears(p.account, "data_request.deadline") == 0, "told the requester")
}

func TestARequestAboutTheMedicalRecordRemindsItsDoctorWithoutItsContent(t *testing.T) {
	d := newDataDesk(t)
	d.clinic.DaysOff = everyDayWorks{}
	p := d.deciding()
	clinical := d.sent(p.account, p.asks("correct", "clinical"))
	answered := d.sent(p.account, p.asks("correct", "clinical"))
	d.put(p.doctor, dataRequestPath(answered, "/answer"), answeredAs("done")).want(204)

	d.remindTwiceOn(11)
	d.check(d.hears(p.doctor, "data_request.deadline") == 1, "the doctor heard about the wrong requests")
	d.check(d.hears(d.admin, "data_request.deadline") == 1, "nobody who follows deadlines was told")
	d.check(d.hears(d.reception, "data_request.deadline") == 0, "the reception has no part in it")
	told := d.db.Notification.Query().Where(notification.TypeEQ("data_request.deadline")).FirstX(ctx)
	d.check(told.Title == "Một yêu cầu về dữ liệu đã quá hạn" && told.Body == "Mở ứng dụng để xem hạn và xử lý.",
		"the notice quotes the request")

	d.put(p.doctor, dataRequestPath(clinical, "/answer"), answeredAs("done")).want(204)
	extended := d.sent(p.account, p.asks("access", "clinical"))
	d.remindTwiceOn(20)
	d.check(d.hears(p.doctor, "data_request.deadline") == 2, "the day before the deadline passed in silence")
	d.put(p.doctor, dataRequestPath(extended, "/extension"), extendedTo(d.dayIn(5), "Cần hội chẩn")).want(204)
	d.remindTwiceOn(23)
	d.check(d.hears(p.doctor, "data_request.deadline") == 3, "the promised day wasn't announced")
}
