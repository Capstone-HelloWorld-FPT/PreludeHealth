package downtime

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciselock"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/treatmentconsent"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type RestoreItem struct {
	PatientID uuid.UUID `json:"patient_id"`
	RecordID  uuid.UUID `json:"record_id"`
}

type restoreBody struct {
	LockedExercises   []RestoreItem `json:"locked_exercises"`
	PausedRoadmaps    []RestoreItem `json:"paused_roadmaps"`
	WithdrawnConsents []RestoreItem `json:"withdrawn_consents"`
}

// restoreCheck lists what a restored backup must not have brought back, for somebody to compare before reopening.
func (f *Feature) restoreCheck(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[restoreBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.OutagesManage); err != nil {
		return nil, err
	}
	out := restoreBody{LockedExercises: []RestoreItem{}, PausedRoadmaps: []RestoreItem{}, WithdrawnConsents: []RestoreItem{}}
	locks, err := f.DB.ExerciseLock.Query().Where(exerciselock.UnlockedAtIsNil()).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, lock := range locks {
		out.LockedExercises = append(out.LockedExercises, RestoreItem{lock.PatientID, lock.RoadmapItemID})
	}
	paused, err := f.DB.RoadmapVersion.Query().
		Where(roadmapversion.StatusEQ(roadmapversion.StatusApproved), roadmapversion.PausedAtNotNil()).WithEpisode().All(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range paused {
		out.PausedRoadmaps = append(out.PausedRoadmaps, RestoreItem{v.Edges.Episode.PatientID, v.ID})
	}
	withdrawn, err := f.DB.TreatmentConsent.Query().
		Where(treatmentconsent.DecisionEQ(treatmentconsent.DecisionWithdrawn)).WithEpisode().All(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range withdrawn {
		out.WithdrawnConsents = append(out.WithdrawnConsents, RestoreItem{c.Edges.Episode.PatientID, c.ID})
	}
	if err := audit.By(acc.ID, "restore_check.viewed").Record(ctx, f.DB); err != nil {
		return nil, err
	}
	return rest.OK(out)
}
