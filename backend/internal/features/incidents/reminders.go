package incidents

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/incidentreport"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

// Remind reminds the head when half of the time to record prevention is gone, and again when it's over.
func (f *Feature) Remind(ctx context.Context) error {
	open, err := f.DB.IncidentReport.Query().
		Where(incidentreport.PreventionIsNil(), incidentreport.PreventionRemindersSentLT(2)).IDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range open {
		if err := f.InTx(ctx, func(db *ent.Client) error { return f.remindOf(ctx, db, id) }); err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) remindOf(ctx context.Context, db *ent.Client, id uuid.UUID) error {
	report, err := db.IncidentReport.Query().Where(incidentreport.IDEQ(id)).ForUpdate().Only(ctx)
	if err != nil {
		return err
	}
	today, due := f.Today(), care.DateOf(report.PreventionDueOn)
	sent := 0
	switch {
	case !today.Before(due):
		sent = 2
	case !today.Before(due.AddDate(0, 0, -preventionDays/2)):
		sent = 1
	}
	if report.Prevention != nil || sent <= report.PreventionRemindersSent {
		return nil
	}
	if err := report.Update().SetPreventionRemindersSent(sent).Exec(ctx); err != nil {
		return err
	}
	return f.TellHolders(ctx, db, care.Notice{
		Type: "incident.prevention_due", Title: "Nhắc ghi cách phòng ngừa sự cố",
		Body: "Hạn ghi cách phòng ngừa: " + due.Format("02/01/2006") + ".",
	}, rbac.IncidentsHandle)
}
