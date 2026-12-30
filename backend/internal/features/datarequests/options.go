package datarequests

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type AskablePatientDTO struct {
	Patient       care.PatientRef `json:"patient"`
	RequesterKind string          `json:"requester_kind" enum:"patient,representative" doc:"What the caller would ask as"`
	MainDoctor    *string         `json:"main_doctor" doc:"Who would handle a clinical request, when there is a main doctor"`
}

type AllowanceDTO struct {
	Kind                       string `json:"kind" enum:"access,correct,provide,restrict,object,erase"`
	AnswerDays                 int    `json:"answer_days"`
	AnswerDaysWithOutsideParty int    `json:"answer_days_with_outside_party"`
	ExtensionDays              int    `json:"extension_days"`
}

type askableBody struct {
	Patients []AskablePatientDTO `json:"patients" doc:"Whose data the caller may ask about, besides their own account"`

	AcknowledgeWorkingDays int            `json:"acknowledge_working_days" doc:"How long until the clinic says how it will do it"`
	Allowances             []AllowanceDTO `json:"allowances" doc:"How long each kind of request may take"`
}

func (f *Feature) options(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[askableBody], error) {
	options := []AskablePatientDTO{}
	var people []*ent.Patient
	add := func(person *ent.Patient, who requester) {
		people = append(people, person)
		options = append(options, AskablePatientDTO{
			Patient: care.ToPatientRef(person), RequesterKind: string(who.kind),
		})
	}

	own, err := f.DB.Patient.Query().Where(patient.AccountIDEQ(acc.ID)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, person := range own {
		maker, err := f.DecisionMakers.For(ctx, f.DB, person.ID)
		if err != nil {
			return nil, err
		}
		if patientMayAsk(maker) {
			add(person, asPatient(person))
		}
	}

	representing, err := f.DB.Representative.Query().
		Where(representative.AccountIDEQ(acc.ID), representative.EndedAtIsNil()).WithPatient().All(ctx)
	if err != nil {
		return nil, err
	}
	for _, named := range representing {
		maker, err := f.DecisionMakers.For(ctx, f.DB, named.PatientID)
		if err != nil {
			return nil, err
		}
		if representativeMayAsk(named, maker) {
			add(named.Edges.Patient, asRepresentative(named))
		}
	}
	if err := f.nameMainDoctors(ctx, acc.ID, people, options); err != nil {
		return nil, err
	}
	return rest.OK(askableBody{options, acknowledgeWithinDays, allowanceList()})
}

func (f *Feature) nameMainDoctors(ctx context.Context, callerID int64, people []*ent.Patient, options []AskablePatientDTO) error {
	patientIDs := make([]uuid.UUID, len(people))
	for i, person := range people {
		patientIDs[i] = person.ID
	}
	doctors, err := f.doctorsOfPatients(ctx, f.DB, patientIDs...)
	if err != nil {
		return err
	}
	chosen := make([]*int64, len(people))
	var chosenIDs []int64
	for i, person := range people {
		for _, id := range doctors[person.ID] {
			if id != callerID && id != care.Or0(person.AccountID) {
				chosen[i] = &id
				chosenIDs = append(chosenIDs, id)
				break
			}
		}
	}
	names, err := care.LoadPeople(ctx, f.DB, chosenIDs, nil)
	if err != nil {
		return err
	}
	for i := range options {
		options[i].MainDoctor = names.Name(chosen[i])
	}
	return nil
}
