package patients

import (
	"context"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/episodeclosure"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

func isMainDoctor(s *sql.Selector) {
	assignment.And(assignment.EndedAtIsNil(), assignment.DoctorIDNotNil())(s)
}

type OpenEpisodeInput struct {
	rest.ID
	Body struct {
		ClientKey     uuid.UUID `json:"client_key"`
		DoctorID      int64     `json:"doctor_id"`
		ConditionCode string    `json:"condition_code" pattern:"^[A-Z][0-9]{2}(\\.[0-9]{1,2})?$" doc:"The ICD-10 code on the referral, such as I63"`
	}
}

func (f *Feature) openEpisode(ctx context.Context, acc *ent.Account, in *OpenEpisodeInput) (*rest.Body[patientBody], error) {
	p, err := f.DB.Patient.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, p, "patient", p.ID, care.Party{Relation: care.Staff, Permission: rbac.AppointmentsStaffAssign})
	if err != nil {
		return nil, err
	}
	_, err = f.Once(ctx, acc.ID, in.Body.ClientKey, "episode.open", func(db *ent.Client) (uuid.UUID, error) {
		// Two requests for one patient wait for each other here.
		p, err := db.Patient.Query().Where(patient.IDEQ(p.ID)).ForUpdate().Only(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		isOpen, err := db.TreatmentEpisode.Query().Where(
			treatmentepisode.PatientIDEQ(p.ID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted),
		).Exist(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if isOpen {
			return uuid.Nil, rest.Refuse("episode_open", "Người bệnh này đang có một đợt điều trị mở.")
		}
		if in.Body.DoctorID == care.Or0(p.AccountID) {
			return uuid.Nil, rest.Invalid("doctor_id", "Hãy chọn một bác sĩ khác.")
		}
		if err := care.RequireRoom(ctx, db, in.Body.DoctorID); err != nil {
			return uuid.Nil, err
		}
		continued, err := f.continuedEpisode(ctx, db, p.ID)
		if err != nil {
			return uuid.Nil, err
		}
		episode, err := db.TreatmentEpisode.Create().SetPatientID(p.ID).SetConditionCode(in.Body.ConditionCode).
			SetNillableContinuesEpisodeID(continued).SetAdmittedAt(f.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		err = db.Assignment.Create().SetEpisodeID(episode.ID).SetDoctorID(in.Body.DoctorID).SetStartedAt(f.Now()).
			SetCreatedBy(acc.ID).Exec(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.Log(ctx, db, actor, &care.Case{Patient: p, Episode: episode}, "episode.opened", "episode", episode.ID); err != nil {
			return uuid.Nil, err
		}
		return episode.ID, f.Tell(ctx, db, care.Notice{
			Type: "episode.opened", Title: "Người bệnh mới", Body: "Bạn là bác sĩ chính của một người bệnh mới. Mở ứng dụng để xem.",
		}, in.Body.DoctorID)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, p.ID)
}

// continuedEpisode is the treatment a new one goes on from: the last one, when the patient stopped or was lost within
// the clinic's window.
func (f *Feature) continuedEpisode(ctx context.Context, db *ent.Client, patientID uuid.UUID) (*uuid.UUID, error) {
	days, isSet, err := settings.NumberIfSet(ctx, db, "continuation_days")
	if err != nil || !isSet {
		return nil, err
	}
	last, err := db.TreatmentEpisode.Query().
		Where(treatmentepisode.PatientIDEQ(patientID), treatmentepisode.StatusEQ(treatmentepisode.StatusDischarged)).
		Order(ent.Desc(treatmentepisode.FieldClosedAt)).First(ctx)
	if ent.IsNotFound(err) || err == nil && (last.ClosedAt == nil || last.ClosedAt.Before(f.Now().AddDate(0, 0, -days))) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stopped, err := db.EpisodeClosure.Query().Where(
		episodeclosure.EpisodeIDEQ(last.ID), episodeclosure.StatusEQ(episodeclosure.StatusClosed),
		episodeclosure.ReasonIn(episodeclosure.ReasonLostContact, episodeclosure.ReasonPatientStopped),
	).Exist(ctx)
	if err != nil || !stopped {
		return nil, err
	}
	return &last.ID, nil
}

type DoctorDTO struct {
	care.AccountRef
	Patients    int  `json:"patients" doc:"How many open episodes they have"`
	MaxPatients int  `json:"max_patients"`
	IsWorking   bool `json:"is_working" doc:"Whether they have a shift at this moment"`
}

type doctorsBody struct {
	Doctors []DoctorDTO `json:"doctors"`
}

func (f *Feature) listDoctors(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[doctorsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AppointmentsStaffAssign); err != nil {
		return nil, err
	}
	rows, err := f.DB.Doctor.Query().Where(doctor.HasAccountWith(account.StatusEQ(account.StatusActive))).
		Order(ent.Asc(doctor.FieldAccountID)).WithAccount().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DoctorDTO, len(rows))
	for i, d := range rows {
		out[i] = DoctorDTO{AccountRef: care.ToAccountRef(d.Edges.Account), MaxPatients: d.MaxPatients}
		out[i].Patients, err = f.DB.Assignment.Query().Where(assignment.DoctorIDEQ(d.AccountID), assignment.EndedAtIsNil()).Count(ctx)
		if err != nil {
			return nil, err
		}
		if out[i].IsWorking, err = f.Shifts.IsWorking(ctx, f.DB, d.AccountID, f.Now()); err != nil {
			return nil, err
		}
	}
	return rest.OK(doctorsBody{out})
}
