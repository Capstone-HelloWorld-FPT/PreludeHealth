package staffing

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/practicereport"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type PracticeReportDTO struct {
	ID        uuid.UUID       `json:"id"`
	Staff     care.AccountRef `json:"staff"`
	Kind      string          `json:"kind" enum:"joined,changed,left"`
	DueOn     *string         `json:"due_on" nullable:"true" format:"date" doc:"Null while the clinic hasn't set the days for a change of hours"`
	CreatedAt time.Time       `json:"created_at"`
}

type practiceReportsBody struct {
	PracticeReports []PracticeReportDTO `json:"practice_reports" doc:"Not sent yet, the earliest deadline first"`
}

func (f *Feature) listPracticeReports(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[practiceReportsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	rows, err := f.DB.PracticeReport.Query().Where(practicereport.ReportedOnIsNil()).WithAccount().
		Order(practicereport.ByDueOn(sql.OrderNullsLast()), practicereport.ByID()).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PracticeReportDTO, len(rows))
	for i, r := range rows {
		out[i] = PracticeReportDTO{r.ID, care.ToAccountRef(r.Edges.Account), string(r.Kind), care.Day(r.DueOn), r.CreatedAt}
	}
	return rest.OK(practiceReportsBody{out})
}

type PracticeReportInput struct {
	rest.ID
	Body struct {
		ReportedOn string `json:"reported_on" format:"date" doc:"The day the clinic told the health authority"`
	}
}

func (f *Feature) sendPracticeReport(ctx context.Context, acc *ent.Account, in *PracticeReportInput) (*struct{}, error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	reported := care.ParseDay(in.Body.ReportedOn)
	if reported.After(f.Today()) {
		return nil, rest.Invalid("reported_on", "Ngày báo không được ở tương lai.")
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		report, err := db.PracticeReport.Query().Where(practicereport.IDEQ(in.ID.ID)).ForUpdate().Only(ctx)
		if err != nil || report.ReportedOn != nil && report.ReportedOn.Equal(reported) {
			return err
		}
		if err := report.Update().SetReportedOn(reported).Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "practice_report.sent").On("account", report.AccountID).Record(ctx, db)
	})
}

// owePracticeReport is for a new version. The clinic sets the days for a change of the hours alone.
func (f *Feature) owePracticeReport(ctx context.Context, db *ent.Client, accountID int64, before *ent.PracticeRegistration, now PracticeDetails) error {
	kind, days, isSet := practicereport.KindJoined, care.ReportDays, true
	if before != nil {
		kind = practicereport.KindChanged
		old := practiceDetailsOf(before)
		old.Hours = now.Hours
		if old.isSameAs(now) {
			var err error
			if days, isSet, err = settings.NumberIfSet(ctx, db, "hours_change_report_days"); err != nil {
				return err
			}
		}
	}
	if !isSet {
		return f.OweReport(ctx, db, accountID, kind, nil)
	}
	dueOn, err := f.AfterDays(ctx, db, care.LegalDeadline, f.Today(), days)
	if err != nil {
		return err
	}
	return f.OweReport(ctx, db, accountID, kind, &dueOn)
}

const (
	reportWarnWorkingDays = 2
	reportNear            = 1
	reportLate            = 2
)

// RemindPracticeReports tells whoever manages the staff once when a deadline is near, and once when it has passed.
func (f *Feature) RemindPracticeReports(ctx context.Context) error {
	horizon, err := f.AfterWorkingDays(ctx, f.DB, care.ClinicDeadline, f.Today(), reportWarnWorkingDays)
	if err != nil {
		return err
	}
	for _, step := range []struct {
		reminder int
		title    string
		isDue    func(time.Time) bool
	}{
		{reportLate, "Đã quá hạn báo Sở Y tế về thay đổi nhân sự", f.IsOverdue},
		{reportNear, "Sắp đến hạn báo Sở Y tế về thay đổi nhân sự", func(due time.Time) bool { return !due.After(horizon) }},
	} {
		waiting, err := f.DB.PracticeReport.Query().Where(practicereport.ReportedOnIsNil(), practicereport.DueOnNotNil(),
			practicereport.RemindersSentLT(step.reminder)).WithAccount().All(ctx)
		if err != nil {
			return err
		}
		for _, r := range waiting {
			if !step.isDue(*r.DueOn) {
				continue
			}
			err := f.InTx(ctx, func(db *ent.Client) error {
				// Skip one that was sent, or that another server reminded about, in the meantime.
				marked, err := db.PracticeReport.Update().Where(practicereport.IDEQ(r.ID), practicereport.ReportedOnIsNil(),
					practicereport.RemindersSentLT(step.reminder)).SetRemindersSent(step.reminder).Save(ctx)
				if err != nil || marked == 0 {
					return err
				}
				return f.TellHolders(ctx, db, care.Notice{
					Type: "practice_report.deadline", Title: step.title,
					Body: "Nhân sự: " + care.ToAccountRef(r.Edges.Account).FullName + ". Hạn báo: " + r.DueOn.Format("02/01/2006") + ".",
				}, rbac.AccountsRolesManage)
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}
