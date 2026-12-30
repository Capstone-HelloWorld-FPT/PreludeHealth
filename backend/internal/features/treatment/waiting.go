package treatment

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type WaitingDraftDTO struct {
	ID        uuid.UUID       `json:"id"`
	Patient   care.PatientRef `json:"patient"`
	VersionNo int             `json:"version_no"`
	Name      *string         `json:"name,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

type WaitingStageDTO struct {
	ExaminationID uuid.UUID       `json:"examination_id"`
	Patient       care.PatientRef `json:"patient"`
	ClinicalStage string          `json:"clinical_stage" enum:"flaccid,spastic,integration"`
	Reason        *string         `json:"reason"`
	ProposedBy    care.AccountRef `json:"proposed_by"`
	ProposedAt    time.Time       `json:"proposed_at"`
}

type WaitingTimeStageDTO struct {
	ExaminationID uuid.UUID       `json:"examination_id"`
	Patient       care.PatientRef `json:"patient"`
	TimeStage     string          `json:"time_stage" enum:"early_recovery,late_recovery,chronic"`
	Reason        *string         `json:"reason"`
	ProposedBy    care.AccountRef `json:"proposed_by"`
	ProposedAt    time.Time       `json:"proposed_at"`
}

type waitingBody struct {
	RoadmapDrafts  []WaitingDraftDTO     `json:"roadmap_drafts" doc:"Oldest first"`
	ClinicalStages []WaitingStageDTO     `json:"clinical_stages" doc:"Oldest first"`
	TimeStages     []WaitingTimeStageDTO `json:"time_stages" doc:"Oldest first"`
}

// waitingDecisions lists what only the main doctor decides, about their own patients.
func (f *Feature) waitingDecisions(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[waitingBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.RoadmapsApprove); err != nil {
		return nil, err
	}
	drafts, err := f.DB.RoadmapVersion.Query().Where(
		roadmapversion.StatusEQ(roadmapversion.StatusDraft), roadmapversion.HasEpisodeWith(care.TreatsAsDoctor(acc.ID)),
	).Order(ent.Asc(roadmapversion.FieldCreatedAt, roadmapversion.FieldID)).
		WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() }).All(ctx)
	if err != nil {
		return nil, err
	}
	stages, err := f.DB.StageAssessment.Query().Where(
		stageassessment.Or(
			stageassessment.ClinicalStageStatusEQ(stageassessment.ClinicalStageStatusProposed),
			stageassessment.TimeStageStatusEQ(stageassessment.TimeStageStatusProposed),
		),
		stageassessment.ClinicalRecordIDNotNil(), stageassessment.HasEpisodeWith(care.TreatsAsDoctor(acc.ID)),
	).Order(ent.Asc(stageassessment.FieldRecordedAt, stageassessment.FieldID)).
		WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() }).WithCreator().WithTimeStageProposer().All(ctx)
	if err != nil {
		return nil, err
	}

	out := waitingBody{
		RoadmapDrafts: make([]WaitingDraftDTO, len(drafts)), ClinicalStages: []WaitingStageDTO{}, TimeStages: []WaitingTimeStageDTO{},
	}
	for i, draft := range drafts {
		out.RoadmapDrafts[i] = WaitingDraftDTO{
			draft.ID, care.ToPatientRef(draft.Edges.Episode.Edges.Patient), draft.VersionNo, draft.Name, draft.CreatedAt,
		}
	}
	for _, stage := range stages {
		// A later examination replaced it, so there is nothing left to decide.
		latest, err := care.LatestExamination(ctx, f.DB, stage.EpisodeID)
		if err != nil {
			return nil, err
		}
		if latest.ID != *stage.ClinicalRecordID {
			continue
		}
		patient := care.ToPatientRef(stage.Edges.Episode.Edges.Patient)
		if care.Or0(stage.ClinicalStageStatus) == stageassessment.ClinicalStageStatusProposed {
			out.ClinicalStages = append(out.ClinicalStages, WaitingStageDTO{
				latest.ID, patient, string(*stage.ClinicalStage), stage.ClinicalStageNote,
				care.ToAccountRef(stage.Edges.Creator), stage.RecordedAt,
			})
		}
		if hasOpenTimeProposal(stage) {
			out.TimeStages = append(out.TimeStages, WaitingTimeStageDTO{
				latest.ID, patient, string(*stage.ProposedTimeStage), stage.ProposedTimeStageReason,
				care.ToAccountRef(stage.Edges.TimeStageProposer), stage.RecordedAt,
			})
		}
	}
	return rest.OK(out)
}
