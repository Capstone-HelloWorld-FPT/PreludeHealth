package staffing

import (
	"context"
	"strings"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/caregiverlink"
	"preludehealth/backend/ent/deathreport"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/refreshtoken"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type DeathReportInput struct {
	rest.ID
	Body struct {
		Informant  string    `json:"informant" minLength:"1" maxLength:"200" pattern:"\\S" doc:"Who brought the news"`
		InformedAt time.Time `json:"informed_at"`
		DiedOn     string    `json:"died_on,omitempty" format:"date" doc:"Empty when nobody knows"`
	}
}

// mayReport opens the patient to their main doctor, and to the desk that takes the phone call.
func (f *Feature) mayReport(ctx context.Context, acc *ent.Account, person *ent.Patient) (care.Actor, error) {
	return f.Require(ctx, acc, person, "patient", person.ID, closer,
		care.Party{Relation: care.Staff, Permission: rbac.AppointmentsManage})
}

// reportDeath stops messages and bookings at once. Ending the treatment stays with the main doctor.
func (f *Feature) reportDeath(ctx context.Context, acc *ent.Account, in *DeathReportInput) (*struct{}, error) {
	person, err := f.DB.Patient.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.mayReport(ctx, acc, person)
	if err != nil {
		return nil, err
	}
	if in.Body.InformedAt.After(f.Now()) {
		return nil, rest.Invalid("informed_at", "Giờ nhận tin không được ở trong tương lai.")
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		person, err := db.Patient.Query().Where(patient.IDEQ(person.ID)).ForUpdate().Only(ctx)
		// Sent twice: the first one counts.
		if err != nil || person.ReportedDeadAt != nil {
			return err
		}
		create := db.DeathReport.Create().SetPatientID(person.ID).SetInformant(strings.TrimSpace(in.Body.Informant)).
			SetInformedAt(in.Body.InformedAt).SetReportedBy(acc.ID).SetCreatedAt(f.Now())
		if in.Body.DiedOn != "" {
			day := care.ParseDay(in.Body.DiedOn)
			if day.After(f.Today()) {
				return rest.Invalid("died_on", "Ngày mất không được ở trong tương lai.")
			}
			create.SetDiedOn(day)
		}
		report, err := create.Save(ctx)
		if err != nil {
			return err
		}
		if err := person.Update().SetReportedDeadAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
		episodes, err := db.TreatmentEpisode.Query().
			Where(treatmentepisode.PatientIDEQ(person.ID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted)).All(ctx)
		if err != nil {
			return err
		}
		for _, episode := range episodes {
			cs := &care.Case{Patient: person, Episode: episode}
			if err := f.Bookings.StopTreatment(ctx, db, actor, cs); err != nil {
				return err
			}
			doctor, err := care.MainDoctorID(ctx, db, episode.ID)
			if err != nil {
				return err
			}
			if err := f.Tell(ctx, db, care.Notice{
				Type: "patient.reported_dead", Title: "Có tin người bệnh đã mất",
				Body: "Hãy xác nhận tin rồi đóng đợt điều trị.",
			}, doctor); err != nil {
				return err
			}
		}
		return f.recordDeath(ctx, db, acc, "patient.death_reported", person, report)
	})
}

func (f *Feature) recordDeath(
	ctx context.Context, db *ent.Client, acc *ent.Account, action string, person *ent.Patient, report *ent.DeathReport,
) error {
	entry := audit.By(acc.ID, action)
	entry.PatientID, entry.OccurredAt = &person.ID, f.Now()
	return entry.On("death_report", report.ID).Record(ctx, db)
}

// withdrawDeathReport restores a patient who was reported dead by mistake. The main doctor does it, also after the
// treatment was closed; a new treatment is then opened as usual.
func (f *Feature) withdrawDeathReport(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	person, err := f.DB.Patient.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if err := f.requireDoctorOfLast(ctx, acc, person); err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		person, err := db.Patient.Query().Where(patient.IDEQ(person.ID)).ForUpdate().Only(ctx)
		if err != nil || person.ReportedDeadAt == nil {
			return err
		}
		report, err := db.DeathReport.Query().
			Where(deathreport.PatientIDEQ(person.ID), deathreport.MistakenAtIsNil()).Order(ent.Desc(deathreport.FieldID)).First(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return err
		}
		if err := person.Update().ClearReportedDeadAt().Exec(ctx); err != nil {
			return err
		}
		if person.AccountID != nil {
			err := db.Account.Update().Where(account.IDEQ(*person.AccountID)).SetStatus(account.StatusActive).Exec(ctx)
			if err != nil {
				return err
			}
		}
		if report == nil {
			return nil
		}
		if err := report.Update().SetMistakenAt(f.Now()).SetMistakenBy(acc.ID).Exec(ctx); err != nil {
			return err
		}
		return f.recordDeath(ctx, db, acc, "patient.death_report_mistaken", person, report)
	})
}

// requireDoctorOfLast lets in the main doctor of the latest treatment, which may have been closed already.
func (f *Feature) requireDoctorOfLast(ctx context.Context, acc *ent.Account, person *ent.Patient) error {
	episode, err := f.DB.TreatmentEpisode.Query().Where(treatmentepisode.PatientIDEQ(person.ID)).
		Order(ent.Desc(treatmentepisode.FieldAdmittedAt)).First(ctx)
	if err != nil {
		return err
	}
	if episode.Status == treatmentepisode.StatusAdmitted {
		_, err := f.Require(ctx, acc, person, "patient", person.ID, closer)
		return err
	}
	doctor, err := care.MainDoctorEverID(ctx, f.DB, episode.ID)
	if err != nil {
		return err
	}
	if doctor != acc.ID {
		return f.Refuse(ctx, acc, person, "patient", person.ID)
	}
	return f.RequirePermission(ctx, acc, rbac.RoadmapsApprove)
}

// lockTheDead locks the account and ends every relative's link, once the main doctor closed the treatment for a death.
func (f *Feature) lockTheDead(ctx context.Context, db *ent.Client, person *ent.Patient) error {
	err := db.Patient.Update().Where(patient.IDEQ(person.ID), patient.ReportedDeadAtIsNil()).SetReportedDeadAt(f.Now()).Exec(ctx)
	if err != nil {
		return err
	}
	err = db.CaregiverLink.Update().
		Where(caregiverlink.PatientIDEQ(person.ID), caregiverlink.StatusNEQ(caregiverlink.StatusEnded)).
		SetStatus(caregiverlink.StatusEnded).SetEndReason(caregiverlink.EndReasonDeceased).SetEndedAt(f.Now()).Exec(ctx)
	if err != nil || person.AccountID == nil {
		return err
	}
	if err := db.Account.UpdateOneID(*person.AccountID).SetStatus(account.StatusSuspended).Exec(ctx); err != nil {
		return err
	}
	_, err = db.RefreshToken.Delete().Where(refreshtoken.AccountIDEQ(*person.AccountID)).Exec(ctx)
	return err
}
