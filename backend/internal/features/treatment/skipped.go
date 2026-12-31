package treatment

import (
	"context"
	"errors"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciseresult"
	"preludehealth/backend/ent/outage"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// The therapists hear of streakDays days to exercise missed in a row. The main doctor hears of less than half of the
// days of the last week, when the week had at least streakDays of them.
const (
	streakDays = 3
	rateDays   = 7
)

// WarnSkipped tells the staff, and never the relatives, about patients who stopped exercising at home.
func (f *Feature) WarnSkipped(ctx context.Context) error {
	episodes, err := f.DB.TreatmentEpisode.Query().
		Where(treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted), treatmentepisode.HospitalizedAtIsNil(),
			treatmentepisode.HasPatientWith(patient.ReportedDeadAtIsNil())).
		WithPatient().All(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, episode := range episodes {
		cs := &care.Case{Patient: episode.Edges.Patient, Episode: episode}
		if err := f.warnSkippedBy(ctx, cs); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func (f *Feature) warnSkippedBy(ctx context.Context, cs *care.Case) error {
	version, err := f.trainable(ctx, f.DB, cs)
	if _, isRefusal := errors.AsType[*rest.Refusal](err); isRefusal || cs.Patient.TrainingAddress == nil {
		return nil
	}
	if err != nil {
		return err
	}
	consent, err := care.LatestConsent(ctx, f.DB, version)
	if err != nil || consent == nil {
		return err
	}
	items, err := itemsOf(ctx, f.DB, version.ID)
	if err != nil {
		return err
	}
	stopped, err := f.limitsOf(ctx, version, items)
	if err != nil {
		return err
	}
	asked := slices.DeleteFunc(items, func(it *ent.RoadmapItem) bool {
		return it.HomeTimesPerDay == nil || !stopped.allowAtHome(it) || stopped.locked[it.ID]
	})

	// Today isn't over, and the day they agreed doesn't count.
	since := care.DateOf(consent.DecidedAt)
	marked, err := f.DB.ExerciseResult.Query().Where(
		exerciseresult.EpisodeIDEQ(cs.Episode.ID), exerciseresult.TherapySessionIDIsNil(), exerciseresult.DoneOnGT(since),
		exerciseresult.ResultNEQ(exerciseresult.ResultNotDone),
	).All(ctx)
	if err != nil {
		return err
	}
	isMarked := map[string]bool{}
	for _, result := range marked {
		isMarked[result.DoneOn.Format(time.DateOnly)] = true
	}
	down, err := f.DB.Outage.Query().Where(outage.KindEQ(outage.KindServer)).All(ctx)
	if err != nil {
		return err
	}
	// Days the server was down don't count: nobody could mark anything.
	wasDown := func(day time.Time) bool {
		return slices.ContainsFunc(down, func(o *ent.Outage) bool {
			return !day.Before(care.DateOf(o.StartedAt)) && (o.EndedAt == nil || !day.After(care.DateOf(*o.EndedAt)))
		})
	}
	streak, isStreakOpen, weekAsked, weekDone := 0, true, 0, 0
	var lastDone time.Time
	for day := f.Today().AddDate(0, 0, -1); day.After(since) && day.After(f.Today().AddDate(0, 0, -30)); day = day.AddDate(0, 0, -1) {
		if wasDown(day) || !slices.ContainsFunc(asked, func(it *ent.RoadmapItem) bool { return isDayOf(it, day) }) {
			continue
		}
		done := isMarked[day.Format(time.DateOnly)]
		if done && isStreakOpen {
			isStreakOpen, lastDone = false, day
		}
		if isStreakOpen {
			streak++
		}
		if !day.Before(f.Today().AddDate(0, 0, -rateDays)) {
			weekAsked++
			if done {
				weekDone++
			}
		}
	}

	// Told once for each run of missed days, and at most once a week about the rate.
	told := cs.Episode.SkipStreakToldOn
	if streak >= streakDays && (told == nil || told.Before(lastDone)) {
		err := f.InTx(ctx, func(db *ent.Client) error {
			if err := db.TreatmentEpisode.UpdateOneID(cs.Episode.ID).SetSkipStreakToldOn(f.Today()).Exec(ctx); err != nil {
				return err
			}
			therapists, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
			if err != nil {
				return err
			}
			return f.Tell(ctx, db, care.Notice{
				Type: "exercise.skipped_in_a_row", Title: "Người bệnh bỏ tập nhiều ngày liền",
				Body: "Một người bệnh bạn phụ trách đã bỏ tập 3 ngày phải tập liên tiếp.",
			}, therapists...)
		})
		if err != nil {
			return err
		}
	}
	told = cs.Episode.SkipRateToldOn
	if weekAsked < streakDays || weekDone*2 >= weekAsked || (told != nil && told.After(f.Today().AddDate(0, 0, -rateDays))) {
		return nil
	}
	// The first week has to be over.
	if since.After(f.Today().AddDate(0, 0, -rateDays-1)) {
		return nil
	}
	return f.InTx(ctx, func(db *ent.Client) error {
		if err := db.TreatmentEpisode.UpdateOneID(cs.Episode.ID).SetSkipRateToldOn(f.Today()).Exec(ctx); err != nil {
			return err
		}
		return f.tellMainDoctor(ctx, db, cs, care.Notice{
			Type: "exercise.skipped_often", Title: "Người bệnh tập dưới một nửa số ngày",
			Body: "Trong 7 ngày qua, một người bệnh của bạn tập dưới 50% số ngày phải tập.",
		})
	})
}
