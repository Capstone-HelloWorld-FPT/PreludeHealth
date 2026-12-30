package patients

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
)

type control struct {
	person     *ent.Patient
	named      *ent.Representative
	assessment *ent.CapacityAssessment
}

func (c *control) maker(today time.Time) care.DecisionMaker {
	return decisionMakerOf(c.person, c.named, c.assessment, today)
}

func (f *Feature) lockControl(ctx context.Context, db *ent.Client, cs *care.Case) (*control, error) {
	if err := cs.LockPatient(ctx, db); err != nil {
		return nil, err
	}
	return controlOf(ctx, db, cs.Patient)
}

func controlOf(ctx context.Context, db *ent.Client, person *ent.Patient) (*control, error) {
	named, err := activeRepresentative(ctx, db, person.ID)
	if err != nil {
		return nil, err
	}
	assessment, err := latestAssessment(ctx, db, person.ID)
	return &control{person, named, assessment}, err
}

func (f *Feature) endRepresentative(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, named *ent.Representative, reason representative.EndReason,
) error {
	update := named.Update().SetEndedAt(f.Now()).SetEndReason(reason)
	if reason != representative.EndReasonPatientDecides {
		update.SetEndedBy(actor.Account.ID)
	}
	if err := update.Exec(ctx); err != nil {
		return err
	}
	return f.Log(ctx, db, actor, cs, "representative.ended", "representative", named.ID)
}

func (f *Feature) tellRepresentativeChanged(ctx context.Context, db *ent.Client, cs *care.Case) error {
	doctor, err := mainDoctorOf(ctx, db, cs.Patient.ID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "representative.changed", Title: "Đổi người đại diện",
		Body: "Người quyết định thay một người bệnh của bạn đã đổi. Mở ứng dụng để xem.",
	}, doctor)
}

func (f *Feature) followUp(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, before, after care.DecisionMaker,
) error {
	hasSwitched := before.Kind != after.Kind || before.RepresentativeID != after.RepresentativeID
	if hasSwitched {
		if err := f.Log(ctx, db, actor, cs, "patient.control_switched", "patient", cs.Patient.ID); err != nil {
			return err
		}
	}
	if after.Kind == care.ClinicDecides && before.Kind != care.ClinicDecides {
		if err := f.AskClinicAboutRunning(ctx, db, cs.Patient); err != nil {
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
		return f.FinishCalls(ctx, db, about, actor.Account.ID, calltask.KindFindRepresentative)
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
