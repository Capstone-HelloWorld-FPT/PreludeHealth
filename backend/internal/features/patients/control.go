package patients

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
)

func (f *Feature) followUp(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, before, after care.DecisionMaker,
) error {
	hasSwitched := before.Kind != after.Kind || before.RepresentativeID != after.RepresentativeID
	if hasSwitched {
		if err := f.Log(ctx, db, actor, cs, "patient.control_switched", "patient", cs.Patient.ID); err != nil {
			return err
		}
	}
	about := care.About{PatientID: cs.Patient.ID}
	if after.Kind == care.PatientDecides {
		if err := f.FinishCalls(ctx, db, about, actor.Account.ID, calltask.KindFindRepresentative); err != nil {
			return err
		}
		didSomebodyElseSign := before.Kind == care.RepresentativeDecides || before.Kind == care.TemporarySignerDecides
		if !didSomebodyElseSign {
			return nil
		}
		return f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindSignAgain, about)
	}
	if err := f.FinishCalls(ctx, db, about, actor.Account.ID, calltask.KindSignAgain); err != nil {
		return err
	}
	if after.Kind == care.RepresentativeDecides {
		return nil
	}
	return f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindFindRepresentative, about)
}

func mainDoctorOf(ctx context.Context, db *ent.Client, patientID uuid.UUID) (int64, error) {
	episode, err := db.TreatmentEpisode.Query().Where(
		treatmentepisode.PatientIDEQ(patientID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return care.MainDoctorID(ctx, db, episode.ID)
}
