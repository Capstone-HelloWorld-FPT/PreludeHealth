package datarequests

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/platform/care"
)

const warnWorkingDaysAhead = 2

const (
	reminderDue  = 1
	reminderLate = 2
)

func (f *Feature) Remind(ctx context.Context) error {
	today := f.Today()
	horizon, err := f.AfterWorkingDays(ctx, f.DB, care.ClinicDeadline, today, warnWorkingDaysAhead)
	if err != nil {
		return err
	}
	answerIsNear := datarequest.Or(
		datarequest.And(datarequest.ExtendedDueOnIsNil(), datarequest.DueOnLTE(horizon)),
		datarequest.ExtendedDueOnLTE(horizon),
	)
	due, err := f.DB.DataRequest.Query().Where(
		datarequest.StatusNEQ(datarequest.StatusAnswered),
		datarequest.Or(
			datarequest.And(
				datarequest.StatusEQ(datarequest.StatusReceived), datarequest.AckDueOnLTE(today),
				datarequest.AckRemindersSentLT(reminderLate),
			),
			datarequest.And(answerIsNear, datarequest.AnswerRemindersSentLT(reminderLate)),
		),
	).IDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range due {
		if err := f.InTx(ctx, func(db *ent.Client) error { return f.remindOf(ctx, db, id, horizon) }); err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) remindOf(ctx context.Context, db *ent.Client, id uuid.UUID, horizon time.Time) error {
	if _, err := db.DataRequest.Query().Where(datarequest.IDEQ(id)).ForUpdate().Only(ctx); err != nil {
		return err
	}
	filed, err := load(ctx, db, datarequest.IDEQ(id))
	if err != nil || filed.Status == datarequest.StatusAnswered {
		return err
	}

	update := db.DataRequest.UpdateOne(filed)
	worst := 0
	if reached := f.ackReminderDue(filed); reached > filed.AckRemindersSent {
		update.SetAckRemindersSent(reached)
		worst = reached
	}
	if reached := f.answerReminderDue(currentDue(filed), horizon); reached > filed.AnswerRemindersSent {
		update.SetAnswerRemindersSent(reached)
		worst = max(worst, reached)
	}
	if worst == 0 {
		return nil
	}

	if err := update.Exec(ctx); err != nil {
		return err
	}
	title := "Một yêu cầu về dữ liệu sắp đến hạn"
	if worst == reminderLate {
		title = "Một yêu cầu về dữ liệu đã quá hạn"
	}
	news := care.Notice{Type: "data_request.deadline", Title: title, Body: "Mở ứng dụng để xem hạn và xử lý."}
	return f.tellStaff(ctx, db, filed, news)
}

func (f *Feature) ackReminderDue(filed *ent.DataRequest) int {
	switch {
	case filed.Status != datarequest.StatusReceived:
		return 0
	case f.IsOverdue(filed.AckDueOn):
		return reminderLate
	case f.Today().Equal(filed.AckDueOn):
		return reminderDue
	default:
		return 0
	}
}

func (f *Feature) answerReminderDue(dueOn, horizon time.Time) int {
	switch {
	case f.IsOverdue(dueOn):
		return reminderLate
	case !dueOn.After(horizon):
		return reminderDue
	default:
		return 0
	}
}
