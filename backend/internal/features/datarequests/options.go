package datarequests

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type AskablePatientDTO struct {
	Patient       care.PatientRef `json:"patient"`
	RequesterKind string          `json:"requester_kind" enum:"patient,representative" doc:"What the caller would ask as"`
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
	add := func(person *ent.Patient, who requester) {
		options = append(options, AskablePatientDTO{care.ToPatientRef(person), string(who.kind)})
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
	return rest.OK(askableBody{options, acknowledgeWithinDays, allowanceList()})
}
