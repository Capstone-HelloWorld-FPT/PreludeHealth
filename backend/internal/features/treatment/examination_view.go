package treatment

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type ExaminationDTO struct {
	ID                   uuid.UUID             `json:"id"`
	EpisodeID            uuid.UUID             `json:"episode_id"`
	VisitID              *uuid.UUID            `json:"visit_id"`
	VersionNo            int                   `json:"version_no"`
	Diagnosis            string                `json:"diagnosis"`
	IsStroke             bool                  `json:"is_stroke"`
	StrokeType           *string               `json:"stroke_type" enum:"ischemic,hemorrhagic,unknown"`
	AffectedSide         *string               `json:"affected_side" enum:"left,right,bilateral"`
	OnsetAt              *time.Time            `json:"onset_at"`
	OnsetHourUnknown     bool                  `json:"onset_hour_unknown" doc:"Only the day of onset_at is known"`
	OnsetEstimated       bool                  `json:"onset_estimated"`
	IsNewStrokeSuspected bool                  `json:"is_new_stroke_suspected"`
	IsEmergency          bool                  `json:"is_emergency" doc:"A new stroke is suspected, or it began less than a day before"`
	NIHSS                *int                  `json:"nihss"`
	MRS                  *int                  `json:"mrs"`
	Barthel              *int                  `json:"barthel"`
	FIM                  *int                  `json:"fim"`
	TimeStage            *string               `json:"time_stage" enum:"hyperacute,early_recovery,late_recovery,chronic"`
	TimeStageSource      *string               `json:"time_stage_source" enum:"auto,override"`
	TimeStageReason      *string               `json:"time_stage_reason" doc:"Why a doctor replaced the counted stage"`
	IsTimeStageUncertain bool                  `json:"is_time_stage_uncertain" doc:"It may be less than a day ago, but nobody knows the hour"`
	TimeStageProposal    *TimeStageProposalDTO `json:"time_stage_proposal" doc:"What a covering doctor would replace the counted stage with"`
	ClinicalStage        *string               `json:"clinical_stage" enum:"flaccid,spastic,integration"`
	ClinicalStageStatus  *string               `json:"clinical_stage_status" enum:"proposed,confirmed,rejected"`
	StageReason          *string               `json:"stage_reason" doc:"Why this clinical stage"`
	Findings             []FindingDTO          `json:"findings"`
	OutpatientFitness    *FitnessDTO           `json:"outpatient_fitness" doc:"Null until a doctor decided"`
	RecordedBy           care.AccountRef       `json:"recorded_by"`
	RecordedAt           time.Time             `json:"recorded_at"`
	IsUnseen             bool                  `json:"is_unseen,omitempty" doc:"Nobody using this account has opened it. Only in a list"`
}

type TimeStageProposalDTO struct {
	TimeStage      string  `json:"time_stage" enum:"early_recovery,late_recovery,chronic"`
	Reason         *string `json:"reason"`
	Status         string  `json:"status" enum:"proposed,confirmed,rejected"`
	DecisionReason *string `json:"decision_reason"`
}

type FindingDTO struct {
	FactorCode string  `json:"factor_code"`
	Answer     string  `json:"answer"`
	BodyRegion *string `json:"body_region"`
	Grade      *int    `json:"grade"`
	ExaminedOn string  `json:"examined_on" format:"date"`
}

type FitnessDTO struct {
	IsFit                  bool            `json:"is_fit"`
	Reason                 string          `json:"reason"`
	Comorbidities          []string        `json:"comorbidities"`
	CurrentMedicines       []string        `json:"current_medicines"`
	DischargePaperFileID   *uuid.UUID      `json:"discharge_paper_file_id"`
	DischargePaperIssuer   *string         `json:"discharge_paper_issuer"`
	DischargePaperDate     *string         `json:"discharge_paper_date" format:"date"`
	NoDischargePaperReason *string         `json:"no_discharge_paper_reason"`
	DecidedBy              care.AccountRef `json:"decided_by"`
	DecidedAt              time.Time       `json:"decided_at"`
}

type examinationBody struct {
	Examination ExaminationDTO `json:"examination"`
}

func (f *Feature) showExamination(ctx context.Context, id uuid.UUID) (*rest.Body[examinationBody], error) {
	record, err := f.DB.ClinicalRecord.Query().Where(clinicalrecord.IDEQ(id)).WithCreator().Only(ctx)
	if err != nil {
		return nil, err
	}
	dto, err := f.examinationDTO(ctx, record)
	if err != nil {
		return nil, err
	}
	return rest.OK(examinationBody{dto})
}

// examinationDTO needs the record's creator loaded.
func (f *Feature) examinationDTO(ctx context.Context, record *ent.ClinicalRecord) (ExaminationDTO, error) {
	findings, err := findingsOf(ctx, f.DB, record.ID)
	if err != nil {
		return ExaminationDTO{}, err
	}
	dto := ExaminationDTO{
		ID: record.ID, EpisodeID: record.EpisodeID, VisitID: record.VisitID, VersionNo: record.VersionNo,
		Diagnosis: record.Diagnosis, IsStroke: record.IsStroke, StrokeType: (*string)(record.StrokeType),
		AffectedSide: (*string)(record.AffectedSide), OnsetAt: record.OnsetAt, OnsetHourUnknown: record.OnsetHourUnknown, OnsetEstimated: record.OnsetEstimated,
		IsNewStrokeSuspected: record.IsNewStrokeSuspected, IsEmergency: isEmergency(record), Findings: make([]FindingDTO, len(findings)),
		RecordedBy: care.ToAccountRef(record.Edges.Creator), RecordedAt: record.RecordedAt,
	}
	for i, it := range findings {
		dto.Findings[i] = FindingDTO{it.FactorCode, it.Value, it.BodyRegion, it.Grade, it.ExaminedOn.Format(time.DateOnly)}
	}
	if record.IsOutpatientFit != nil {
		dto.OutpatientFitness = toFitnessDTO(record)
	}
	assessment, err := assessmentOf(ctx, f.DB, record.ID)
	if err != nil {
		return ExaminationDTO{}, err
	}
	if assessment != nil {
		dto.NIHSS, dto.MRS, dto.Barthel, dto.FIM = assessment.Nihss, assessment.Mrs, assessment.Barthel, assessment.Fim
		dto.TimeStage, dto.TimeStageSource = (*string)(assessment.TimeStage), (*string)(assessment.TimeStageSource)
		dto.ClinicalStage, dto.ClinicalStageStatus = (*string)(assessment.ClinicalStage), (*string)(assessment.ClinicalStageStatus)
		dto.StageReason, dto.TimeStageReason = assessment.ClinicalStageNote, assessment.OverrideReason
		isHyperacute := assessment.TimeStage != nil && *assessment.TimeStage == stageassessment.TimeStageHyperacute
		dto.IsTimeStageUncertain = isHyperacute && record.OnsetHourUnknown
		if assessment.ProposedTimeStage != nil {
			dto.TimeStageProposal = &TimeStageProposalDTO{
				TimeStage: string(*assessment.ProposedTimeStage), Reason: assessment.ProposedTimeStageReason,
				Status: string(*assessment.TimeStageStatus), DecisionReason: assessment.TimeStageDecisionNote,
			}
		}
	}
	return dto, nil
}

func toFitnessDTO(record *ent.ClinicalRecord) *FitnessDTO {
	return &FitnessDTO{
		IsFit: *record.IsOutpatientFit, Reason: care.Or0(record.OutpatientFitReason),
		Comorbidities: record.Comorbidities, CurrentMedicines: record.CurrentMedicines,
		DischargePaperFileID: record.DischargePaperFileID, DischargePaperIssuer: record.DischargePaperIssuer,
		DischargePaperDate: care.Day(record.DischargePaperDate), NoDischargePaperReason: record.DischargePaperMissingReason,
		DecidedBy: care.ToAccountRef(record.Edges.Creator), DecidedAt: record.RecordedAt,
	}
}

// assessmentOf is the scores and stage of an examination, or nil.
func assessmentOf(ctx context.Context, db *ent.Client, recordID uuid.UUID) (*ent.StageAssessment, error) {
	assessment, err := db.StageAssessment.Query().Where(stageassessment.ClinicalRecordIDEQ(recordID)).
		Order(ent.Desc(stageassessment.FieldRecordedAt, stageassessment.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return assessment, err
}
