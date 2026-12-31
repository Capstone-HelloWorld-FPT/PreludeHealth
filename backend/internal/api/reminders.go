package api

import (
	"context"

	"github.com/go-co-op/gocron/v2"

	"preludehealth/backend/internal/features/bookings"
	"preludehealth/backend/internal/features/complaints"
	"preludehealth/backend/internal/features/databreaches"
	"preludehealth/backend/internal/features/datarequests"
	"preludehealth/backend/internal/features/delegations"
	"preludehealth/backend/internal/features/notifications"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/features/shifts"
	"preludehealth/backend/internal/features/staffing"
	"preludehealth/backend/internal/features/treatment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
)

// ScheduleReminders looks for work that nobody has done in time. Each reminder is stored with what it is about, so a
// restart never sends one twice. The clock decides when they run, so frequent restarts never put them off.
func ScheduleReminders(cfg config.Config, scheduler gocron.Scheduler, clinic *care.Clinic) error {
	for _, job := range []struct {
		name string
		cron string
		run  func(ctx context.Context) error
	}{
		{"data_breaches.remind", "*/5 * * * *", (&databreaches.Feature{Clinic: clinic}).Remind},
		{"head_delegations.remind", "0 * * * *", (&delegations.Feature{Clinic: clinic}).Remind},
		{"treatment.remind", "0 * * * *", (&treatment.Feature{Clinic: clinic}).Remind},
		{"episode_closures.remind", "0 * * * *", (&staffing.Feature{Clinic: clinic}).RemindClosures},
		{"alerts.escalate", "*/5 * * * *", (&treatment.Feature{Clinic: clinic}).Escalate},
		{"therapy_orders.remind", "0 * * * *", (&staffing.Feature{Clinic: clinic}).RemindWaiting},
		{"practice_reports.remind", "0 * * * *", (&staffing.Feature{Clinic: clinic}).RemindPracticeReports},
		{"notifications.email", "* * * * *", (&notifications.Feature{DB: clinic.DB, Now: clinic.Now, Mailer: newMailer(cfg)}).SendEmails},
		{"audit.write_pending", "* * * * *", clinic.WritePendingLog},
		{"visits.check_planned", "0 * * * *", (&bookings.Feature{Clinic: clinic}).CheckPlanned},
		{"patients.remind_turned_18", "0 * * * *", (&patients.Feature{Clinic: clinic}).RemindTurned18},
		{"roadmaps.check_sources", "*/5 * * * *", (&treatment.Feature{Clinic: clinic}).UpdateSources},
		{"clinic_closures.remind", "0 * * * *", (&shifts.Feature{Clinic: clinic}).RemindNextYear},
		{"complaints.remind", "0 * * * *", (&complaints.Feature{Clinic: clinic}).Remind},
		{"data_requests.remind", "0 * * * *", (&datarequests.Feature{Clinic: clinic}).Remind},
	} {
		if _, err := scheduler.NewJob(gocron.CronJob(job.cron, false), gocron.NewTask(job.run), gocron.WithName(job.name)); err != nil {
			return err
		}
	}
	return nil
}
