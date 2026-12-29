package complaints

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func (f *Feature) Remind(ctx context.Context) error {
	today := f.Today()
	answerIsDue := complaint.Or(
		complaint.And(complaint.ExtendedDueOnIsNil(), complaint.AnswerDueOnLTE(today)),
		complaint.ExtendedDueOnLTE(today),
	)
	due, err := f.DB.Complaint.Query().Where(
		complaint.StatusNEQ(complaint.StatusAnswered),
		complaint.Or(
			complaint.And(
				complaint.StatusEQ(complaint.StatusReceived), complaint.AckDueOnLTE(today), complaint.AckRemindersSentLT(2),
			),
			complaint.And(answerIsDue, complaint.AnswerRemindersSentLT(2)),
		),
	).IDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range due {
		if err := f.InTx(ctx, func(db *ent.Client) error { return f.remindOf(ctx, db, id) }); err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) remindOf(ctx context.Context, db *ent.Client, id uuid.UUID) error {
	if _, err := db.Complaint.Query().Where(complaint.IDEQ(id)).ForUpdate().Only(ctx); err != nil {
		return err
	}
	filed, err := load(ctx, db, complaint.IDEQ(id))
	if err != nil || filed.Status == complaint.StatusAnswered {
		return err
	}

	update := db.Complaint.UpdateOne(filed)
	alsoTell := []rbac.Permission{rbac.ComplaintsManage}
	worst := 0
	if reached := f.remindersDue(filed.AckDueOn); filed.Status == complaint.StatusReceived && reached > filed.AckRemindersSent {
		update.SetAckRemindersSent(reached)
		worst = reached
		if filed.Category == complaint.CategoryAdministrative && !filed.IsAboutHead {
			alsoTell = append(alsoTell, rbac.ComplaintsReceive)
		}
	}
	if reached := f.remindersDue(currentDue(filed)); reached > filed.AnswerRemindersSent {
		update.SetAnswerRemindersSent(reached)
		worst = max(worst, reached)
	}
	if worst == 0 {
		return nil
	}

	if err := update.Exec(ctx); err != nil {
		return err
	}
	title := "Một khiếu nại sắp quá hạn"
	if worst == 2 {
		title = "Một khiếu nại đã quá hạn"
	}
	news := care.Notice{Type: "complaint.deadline", Title: title, Body: "Mở ứng dụng để xem và xử lý."}
	return f.tellStaff(ctx, db, filed, news, alsoTell...)
}

func (f *Feature) remindersDue(dueOn time.Time) int {
	switch {
	case f.IsOverdue(dueOn):
		return 2
	case f.Today().Equal(dueOn):
		return 1
	default:
		return 0
	}
}
