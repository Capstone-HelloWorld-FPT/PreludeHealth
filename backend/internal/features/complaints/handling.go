package complaints

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
)

type AnswererDTO struct {
	Name            string      `json:"name"`
	Title           *care.Title `json:"title" enum:"head,second_approver,doctor,therapist,reception,admin"`
	IsSystemAccount bool        `json:"is_system_account" doc:"A top administrator of the system, who may do everything"`
}

type HandlingDTO struct {
	Answerers       []AnswererDTO `json:"answerers" doc:"Who may answer it now. Empty once answered, or when only a letter can"`
	MainDoctor      *string       `json:"main_doctor" doc:"The patient's main doctor, for a clinical complaint"`
	IsPatientSender bool          `json:"is_patient_sender"`
	CanOpenRecord   bool          `json:"can_open_record" doc:"Whether the caller may open the patient's record"`
	RecordedBy      *string       `json:"recorded_by" doc:"Who recorded it at the desk or by phone"`
	RecordedByTitle *care.Title   `json:"recorded_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
}

func (f *Feature) describeForHandler(
	ctx context.Context, acc *ent.Account, filed *ent.Complaint, details *ComplaintDetailsDTO,
) error {
	handling := &HandlingDTO{Answerers: []AnswererDTO{}}
	details.Handling = handling

	var err error
	if handling.Answerers, err = f.answerersOf(ctx, filed); err != nil {
		return err
	}
	if filed.Channel != complaint.ChannelApp {
		creator, err := f.DB.Account.Get(ctx, filed.CreatedBy)
		if err != nil {
			return err
		}
		name := care.AccountName(creator)
		handling.RecordedBy = &name
		if handling.RecordedByTitle, err = f.Titles().Of(ctx, &creator.ID, asReception); err != nil {
			return err
		}
	}

	about, err := f.patientBehind(ctx, filed)
	if err != nil {
		return err
	}
	if details.SenderPhone == nil {
		if details.SenderPhone, err = f.recordedPhone(ctx, filed.SenderAccountID); err != nil {
			return err
		}
	}
	if about == nil {
		return nil
	}

	ref := care.ToPatientRef(about)
	details.Patient = &ref
	handling.IsPatientSender = about.AccountID != nil && care.Or0(filed.SenderAccountID) == *about.AccountID
	if _, handling.CanOpenRecord, err = f.Find(ctx, acc, about, care.RecordOpeners...); err != nil {
		return err
	}
	if filed.Category == complaint.CategoryClinical {
		handling.MainDoctor, err = f.mainDoctorName(ctx, about)
	}
	return err
}

func (f *Feature) answerersOf(ctx context.Context, filed *ent.Complaint) ([]AnswererDTO, error) {
	answerers := []AnswererDTO{}
	if filed.Status == complaint.StatusAnswered {
		return answerers, nil
	}
	ids, err := f.respondersOf(ctx, f.DB, filed)
	if err != nil {
		return nil, err
	}
	accounts, err := f.DB.Account.Query().Where(account.IDIn(ids...)).Order(ent.Asc(account.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	titles := f.Titles()
	for _, one := range accounts {
		title, err := titles.Of(ctx, &one.ID, answererRules(filed)...)
		if err != nil {
			return nil, err
		}
		answerers = append(answerers, AnswererDTO{
			Name: care.AccountName(one), Title: title, IsSystemAccount: f.Checker.IsSuperAdmin(one),
		})
	}
	return answerers, nil
}

func (f *Feature) patientBehind(ctx context.Context, filed *ent.Complaint) (*ent.Patient, error) {
	query := f.DB.Patient.Query()
	switch {
	case filed.PatientID != nil:
		query.Where(patient.IDEQ(*filed.PatientID))
	case filed.SenderAccountID != nil:
		query.Where(patient.AccountIDEQ(*filed.SenderAccountID))
	default:
		return nil, nil
	}
	about, err := query.Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return about, err
}

func (f *Feature) recordedPhone(ctx context.Context, senderID *int64) (*string, error) {
	if senderID == nil {
		return nil, nil
	}
	own, err := f.DB.Patient.Query().Where(patient.AccountIDEQ(*senderID), patient.PhoneNotNil()).Only(ctx)
	if err == nil {
		return own.Phone, nil
	}
	if !ent.IsNotFound(err) {
		return nil, err
	}
	role, err := f.DB.Representative.Query().Where(
		representative.AccountIDEQ(*senderID), representative.EndedAtIsNil(), representative.PhoneNotNil(),
	).Order(ent.Desc(representative.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return role.Phone, nil
}

func (f *Feature) mainDoctorName(ctx context.Context, about *ent.Patient) (*string, error) {
	found, err := f.DB.Assignment.Query().Where(
		assignment.EndedAtIsNil(), assignment.DoctorIDNotNil(),
		assignment.HasEpisodeWith(treatmentepisode.PatientIDEQ(about.ID)),
	).Order(ent.Desc(assignment.FieldID)).WithDoctor().First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	name := care.AccountName(found.Edges.Doctor)
	return &name, nil
}
