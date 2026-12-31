package exercisevideos

import (
	"context"
	"errors"

	"preludehealth/backend/ent/exercisevideo"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/audit"
)

// DeleteOfClosed removes the videos of treatments that have ended. The log keeps that each one existed.
func (f *Feature) DeleteOfClosed(ctx context.Context) error {
	videos, err := f.DB.ExerciseVideo.Query().
		Where(exercisevideo.HasEpisodeWith(treatmentepisode.StatusEQ(treatmentepisode.StatusDischarged))).
		WithEpisode().All(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, video := range videos {
		// The file first: if the row went first and this failed, nobody would find the file again.
		if err := f.Bucket.Delete(ctx, keyOf(video.ID)); err != nil {
			failed = append(failed, err)
			continue
		}
		if err := f.DB.ExerciseVideo.DeleteOneID(video.ID).Exec(ctx); err != nil {
			failed = append(failed, err)
			continue
		}
		entry := audit.Entry{Action: "exercise.video_deleted", PatientID: &video.Edges.Episode.PatientID, OccurredAt: f.Now()}
		failed = append(failed, entry.On("exercise_video", video.ID).Record(ctx, f.DB))
	}
	return errors.Join(failed...)
}
