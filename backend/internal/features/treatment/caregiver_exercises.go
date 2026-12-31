package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// helper finds a patient who opened their exercises to this relative.
func (f *Feature) helper(ctx context.Context, acc *ent.Account, patientID uuid.UUID) (care.Actor, *ent.Patient, *care.Case, error) {
	person, err := f.DB.Patient.Get(ctx, patientID)
	if err != nil {
		return care.Actor{}, nil, nil, err
	}
	actor, err := f.Require(ctx, acc, person, "patient", person.ID, care.Party{Relation: care.Caregiver, Group: care.RoadmapGroup})
	if err != nil {
		return actor, nil, nil, err
	}
	episode, err := f.DB.TreatmentEpisode.Query().
		Where(treatmentepisode.PatientIDEQ(person.ID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted)).
		Order(ent.Desc(treatmentepisode.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return actor, person, nil, nil
	}
	if err != nil {
		return actor, nil, nil, err
	}
	cs, err := f.Case(ctx, f.DB, episode.ID)
	return actor, person, cs, err
}

func (f *Feature) patientExercises(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[myExercisesBody], error) {
	actor, person, cs, err := f.helper(ctx, acc, in.ID)
	if err != nil {
		return nil, err
	}
	// Written before the data goes out: without the log, nothing is shown.
	if cs != nil {
		if err := f.LogView(ctx, actor, cs, "treatment_episode", cs.Episode.ID); err != nil {
			return nil, err
		}
	}
	return f.exercisesOf(ctx, person, cs)
}

type HelperResultInput struct {
	rest.ID
	ItemID uuid.UUID `path:"item" format:"uuid"`
	Body   HomeResult
}

func (f *Feature) recordForPatient(ctx context.Context, acc *ent.Account, in *HelperResultInput) (*rest.Body[myExercisesBody], error) {
	actor, person, cs, err := f.helper(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	return f.storeAtHome(ctx, acc, actor, person, cs, in.ItemID, in.Body)
}
