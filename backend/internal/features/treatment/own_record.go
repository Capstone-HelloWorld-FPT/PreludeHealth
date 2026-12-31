package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/episodeclosure"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type RecordEpisodeDTO struct {
	ID         uuid.UUID `json:"id"`
	Status     string    `json:"status" enum:"admitted,discharged,cancelled"`
	AdmittedOn string    `json:"admitted_on" format:"date"`
	ClosedOn   *string   `json:"closed_on" format:"date"`
	Summary    *string   `json:"summary" doc:"What the doctor wrote when the treatment ended"`
	// Left out for a representative whom the family chose: they see the summary only.
	Diagnosis *string `json:"diagnosis,omitempty"`
}

type patientRecordBody struct {
	Patient  care.PatientRef    `json:"patient"`
	Episodes []RecordEpisodeDTO `json:"episodes" doc:"Newest first"`
}

// patientRecord is the clinical record as the patient's side may read it. It never has drafts, handover notes, identity
// numbers or incident reports.
func (f *Feature) patientRecord(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[patientRecordBody], error) {
	person, err := f.DB.Patient.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, person, "patient", person.ID,
		care.Party{Relation: care.Decider}, care.Party{Relation: care.Patient},
		care.Party{Relation: care.Caregiver, Group: care.RecordGroup})
	if err != nil {
		return nil, err
	}
	isSummaryOnly := false
	if actor.Is(care.Decider) {
		maker, err := f.DecisionMakers.For(ctx, f.DB, person.ID)
		if err != nil {
			return nil, err
		}
		isSummaryOnly = maker.Kind == care.RepresentativeDecides && !maker.MayConsentToData
	}
	episodes, err := f.DB.TreatmentEpisode.Query().Where(treatmentepisode.PatientIDEQ(person.ID)).
		Order(ent.Desc(treatmentepisode.FieldAdmittedAt)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := patientRecordBody{Patient: care.ToPatientRef(person), Episodes: []RecordEpisodeDTO{}}
	for _, episode := range episodes {
		dto := RecordEpisodeDTO{
			ID: episode.ID, Status: string(episode.Status), AdmittedOn: *care.Day(&episode.AdmittedAt), ClosedOn: care.Day(episode.ClosedAt),
		}
		closure, err := f.DB.EpisodeClosure.Query().
			Where(episodeclosure.EpisodeIDEQ(episode.ID), episodeclosure.StatusEQ(episodeclosure.StatusClosed)).First(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return nil, err
		}
		if closure != nil {
			dto.Summary = &closure.Summary
		}
		if !isSummaryOnly {
			examination, err := care.LatestExamination(ctx, f.DB, episode.ID)
			if err != nil {
				return nil, err
			}
			if examination != nil {
				dto.Diagnosis = &examination.Diagnosis
			}
		}
		out.Episodes = append(out.Episodes, dto)
	}
	cs := &care.Case{Patient: person}
	if actor.Is(care.Caregiver) {
		if err := f.Log(ctx, f.DB, actor, cs, "record.viewed", "patient", person.ID); err != nil {
			return nil, err
		}
	}
	return rest.OK(out)
}
