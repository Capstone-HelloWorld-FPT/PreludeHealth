package api

import (
	"context"
	"log/slog"

	"preludehealth/backend/internal/features/treatment"
	"preludehealth/backend/internal/platform/care"
)

func SourceWatcher(clinic *care.Clinic) func(context.Context) {
	return func(ctx context.Context) {
		err := (&treatment.Feature{Clinic: clinic}).UpdateSources(context.WithoutCancel(ctx))
		if err != nil {
			slog.ErrorContext(ctx, "roadmaps citing a changed source were not updated; the scheduled job will try again", "err", err)
		}
	}
}
