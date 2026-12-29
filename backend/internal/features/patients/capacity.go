package patients

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/capacityassessment"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type CapacityAssessmentDTO struct {
	ID         uuid.UUID       `json:"id"`
	CanDecide  bool            `json:"can_decide"`
	Reason     string          `json:"reason"`
	AssessedBy care.AccountRef `json:"assessed_by"`
	AssessedAt time.Time       `json:"assessed_at"`
}

func toCapacityAssessmentDTO(a *ent.CapacityAssessment) CapacityAssessmentDTO {
	return CapacityAssessmentDTO{
		ID: a.ID, CanDecide: a.CanDecide, Reason: a.Reason,
		AssessedBy: care.ToAccountRef(a.Edges.Assessor), AssessedAt: a.AssessedAt,
	}
}

type capacityAssessmentsBody struct {
	Assessments []CapacityAssessmentDTO `json:"capacity_assessments" doc:"Newest first"`
}

type capacityAssessmentBody struct {
	Assessment CapacityAssessmentDTO `json:"capacity_assessment"`
}

func requireAssessable(person *ent.Patient, named *ent.Representative, today time.Time) error {
	if isUnderAge(person, today) {
		return rest.Refuse("under_age", "Người bệnh dưới 18 tuổi không cần đánh giá.")
	}
	if named != nil && isAppointedForAdult(person, named) {
		return rest.Refuse("court_decision", "Đã có quyết định của tòa hoặc quyết định giám hộ. Hãy cập nhật giấy tờ trước.")
	}
	return nil
}

func (f *Feature) flagCapacity(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[patientBody], error) {
	person, err := f.DB.Patient.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	editor := care.Party{Relation: care.Staff, Permission: rbac.PatientsUpdate}
	actor, err := f.Require(ctx, acc, person, "patient", in.ID, editor)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		cs := &care.Case{Patient: person}
		if err := cs.LockPatient(ctx, db); err != nil {
			return err
		}
		named, err := activeRepresentative(ctx, db, in.ID)
		if err != nil {
			return err
		}
		if err := requireAssessable(cs.Patient, named, f.Today()); err != nil {
			return err
		}
		if cs.Patient.CapacityFlaggedAt != nil {
			return nil
		}
		err = cs.Patient.Update().SetCapacityFlaggedAt(f.Now()).SetCapacityFlaggedBy(acc.ID).
			SetCapacityFlagSource(patient.CapacityFlagSourceReception).Exec(ctx)
		if err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "patient.capacity_flagged", "patient", in.ID)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, in.ID)
}

type AssessCapacityInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		CanDecide bool      `json:"can_decide"`
		Reason    string    `json:"reason" minLength:"1" maxLength:"1000" pattern:"\\S"`
	}
}

func (f *Feature) assessCapacity(ctx context.Context, acc *ent.Account, in *AssessCapacityInput) (*rest.Body[capacityAssessmentBody], error) {
	person, err := f.DB.Patient.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, person, "patient", person.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.VisitsManage},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.VisitsManage})
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "patient.assess_capacity", func(db *ent.Client) (uuid.UUID, error) {
		return f.storeCapacity(ctx, db, actor, &care.Case{Patient: person}, in)
	})
	if err != nil {
		return nil, err
	}
	assessment, err := f.DB.CapacityAssessment.Query().Where(capacityassessment.IDEQ(id)).WithAssessor().Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(capacityAssessmentBody{toCapacityAssessmentDTO(assessment)})
}

func (f *Feature) storeCapacity(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *AssessCapacityInput,
) (uuid.UUID, error) {
	if err := cs.LockPatient(ctx, db); err != nil {
		return uuid.Nil, err
	}
	named, err := activeRepresentative(ctx, db, cs.Patient.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := requireAssessable(cs.Patient, named, f.Today()); err != nil {
		return uuid.Nil, err
	}
	latest, err := latestAssessment(ctx, db, cs.Patient.ID)
	if err != nil {
		return uuid.Nil, err
	}
	before := decisionMakerOf(cs.Patient, named, latest, f.Today())

	create := db.CapacityAssessment.Create().SetPatientID(cs.Patient.ID).SetCanDecide(in.Body.CanDecide).
		SetReason(strings.TrimSpace(in.Body.Reason)).SetAssessedBy(actor.Account.ID).SetAssessedAt(f.Now())
	if actor.Is(care.CoveringDoctor) {
		covered, err := db.Visit.Query().Where(
			visit.PatientIDEQ(cs.Patient.ID), visit.CoveringDoctorIDEQ(actor.Account.ID), visit.StatusEQ(visit.StatusCheckedIn),
		).First(ctx)
		if ent.IsNotFound(err) {
			return uuid.Nil, rbac.ErrForbidden
		}
		if err != nil {
			return uuid.Nil, err
		}
		create.SetVisitID(covered.ID)
	}
	assessment, err := create.Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "patient.capacity_assessed", "capacity_assessment", assessment.ID); err != nil {
		return uuid.Nil, err
	}
	cs.Patient, err = cs.Patient.Update().ClearCapacityFlaggedAt().ClearCapacityFlaggedBy().ClearCapacityFlagSource().Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if in.Body.CanDecide && before.Kind == care.RepresentativeDecides {
		err := named.Update().SetEndedAt(f.Now()).SetEndReason(representative.EndReasonPatientDecides).Exec(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.Log(ctx, db, actor, cs, "representative.ended", "representative", named.ID); err != nil {
			return uuid.Nil, err
		}
		named = nil
	}

	after := decisionMakerOf(cs.Patient, named, assessment, f.Today())
	if err := f.followUp(ctx, db, actor, cs, before, after); err != nil {
		return uuid.Nil, err
	}
	if !actor.Is(care.CoveringDoctor) {
		return assessment.ID, nil
	}
	doctor, err := mainDoctorOf(ctx, db, cs.Patient.ID)
	if err != nil {
		return uuid.Nil, err
	}
	return assessment.ID, f.Tell(ctx, db, care.Notice{
		Type: "patient.capacity_assessed", Title: "Đã đánh giá khả năng tự quyết",
		Body: "Khả năng tự quyết của một người bệnh đã được đánh giá. Mở ứng dụng để xem.",
	}, doctor)
}

func (f *Feature) listCapacityAssessments(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[capacityAssessmentsBody], error) {
	person, err := f.DB.Patient.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, person, "patient", in.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Staff, Permission: rbac.RoadmapsViewAll})
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, &care.Case{Patient: person}, "patient", in.ID); err != nil {
		return nil, err
	}
	rows, err := f.DB.CapacityAssessment.Query().Where(capacityassessment.PatientIDEQ(in.ID)).
		Order(ent.Desc(capacityassessment.FieldAssessedAt, capacityassessment.FieldID)).WithAssessor().All(ctx)
	if err != nil {
		return nil, err
	}
	assessments := make([]CapacityAssessmentDTO, len(rows))
	for i, row := range rows {
		assessments[i] = toCapacityAssessmentDTO(row)
	}
	return rest.OK(capacityAssessmentsBody{assessments})
}
