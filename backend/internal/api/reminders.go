package api

import (
	"context"

	"github.com/go-co-op/gocron/v2"

	"preludehealth/backend/internal/features/bookings"
	"preludehealth/backend/internal/features/complaints"
	"preludehealth/backend/internal/features/databreaches"
	"preludehealth/backend/internal/features/datarequests"
	"preludehealth/backend/internal/features/delegations"
	"preludehealth/backend/internal/features/downtime"
	"preludehealth/backend/internal/features/exercisevideos"
	"preludehealth/backend/internal/features/incidents"
	"preludehealth/backend/internal/features/notifications"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/features/shifts"
	"preludehealth/backend/internal/features/staffing"
	"preludehealth/backend/internal/features/treatment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/storage"
)

// ScheduleReminders looks for work that nobody has done in time. Each reminder is stored with what it is about, so a
// restart never sends one twice. The clock decides when they run, so frequent restarts never put them off.
func ScheduleReminders(cfg config.Config, scheduler gocron.Scheduler, clinic *care.Clinic) error {
	for _, job := range []struct {
		name string
		cron string
		run  func(ctx context.Context) error
	}{
		{"downtime_packs.remind", "0 * * * *", (&downtime.Feature{Clinic: clinic}).Remind},
		{"data_breaches.remind", "*/5 * * * *", (&databreaches.Feature{Clinic: clinic}).Remind},
		{"incidents.remind", "0 * * * *", (&incidents.Feature{Clinic: clinic}).Remind},
		{"head_delegations.remind", "0 * * * *", (&delegations.Feature{Clinic: clinic}).Remind},
		{"treatment.remind", "0 * * * *", (&treatment.Feature{Clinic: clinic}).Remind},
		{"episode_closures.remind", "0 * * * *", (&staffing.Feature{Clinic: clinic}).RemindClosures},
		{"alerts.escalate", "*/5 * * * *", (&treatment.Feature{Clinic: clinic}).Escalate},
		{"therapy_orders.remind", "0 * * * *", (&staffing.Feature{Clinic: clinic}).RemindWaiting},
		{"practice_reports.remind", "0 * * * *", (&staffing.Feature{Clinic: clinic}).RemindPracticeReports},
		{"notifications.email", "* * * * *", (&notifications.Feature{DB: clinic.DB, Now: clinic.Now, Mailer: newMailer(cfg)}).SendEmails},
		{"audit.write_pending", "* * * * *", clinic.WritePendingLog},
		{"exercises.warn_skipped", "0 6 * * *", (&treatment.Feature{Clinic: clinic}).WarnSkipped},
		{"episodes.remind_long_stays", "0 * * * *", (&staffing.Feature{Clinic: clinic}).RemindLongStays},
		{"therapy_sessions.mark_missed", "*/5 * * * *", (&bookings.Feature{Clinic: clinic}).MarkMissed},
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

// ScheduleVideoCleanup deletes the videos of treatments that have ended. It needs the bucket, unlike the reminders.
func ScheduleVideoCleanup(scheduler gocron.Scheduler, clinic *care.Clinic, bucket *storage.S3) error {
	cleaner := &exercisevideos.Feature{Clinic: clinic, Bucket: bucket}
	_, err := scheduler.NewJob(gocron.CronJob("0 * * * *", false), gocron.NewTask(cleaner.DeleteOfClosed),
		gocron.WithName("exercise_videos.delete_of_closed"))
	return err
}
