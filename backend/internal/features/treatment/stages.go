package treatment

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalfinding"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type ExaminationDTO struct {
	ID                   uuid.UUID       `json:"id"`
	EpisodeID            uuid.UUID       `json:"episode_id"`
	VisitID              *uuid.UUID      `json:"visit_id"`
	VersionNo            int             `json:"version_no"`
	Diagnosis            string          `json:"diagnosis"`
	IsStroke             bool            `json:"is_stroke"`
	StrokeType           *string         `json:"stroke_type" enum:"ischemic,hemorrhagic,unknown"`
	AffectedSide         *string         `json:"affected_side" enum:"left,right,bilateral"`
	OnsetAt              *time.Time      `json:"onset_at"`
	OnsetEstimated       bool            `json:"onset_estimated"`
	IsNewStrokeSuspected bool            `json:"is_new_stroke_suspected"`
	IsEmergency          bool            `json:"is_emergency" doc:"A new stroke is suspected, or it began less than a day before"`
	NIHSS                *int            `json:"nihss"`
	MRS                  *int            `json:"mrs"`
	Barthel              *int            `json:"barthel"`
	TimeStage            *string         `json:"time_stage" enum:"hyperacute,early_recovery,late_recovery,chronic"`
	TimeStageSource      *string         `json:"time_stage_source" enum:"auto,override"`
	ClinicalStage        *string         `json:"clinical_stage" enum:"flaccid,spastic,integration"`
	ClinicalStageStatus  *string         `json:"clinical_stage_status" enum:"proposed,confirmed,rejected"`
	StageReason          *string         `json:"stage_reason"`
	Findings             []FindingDTO    `json:"findings"`
	OutpatientFitness    *FitnessDTO     `json:"outpatient_fitness" doc:"Null until a doctor decided"`
	RecordedBy           care.AccountRef `json:"recorded_by"`
	RecordedAt           time.Time       `json:"recorded_at"`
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
		AffectedSide: (*string)(record.AffectedSide), OnsetAt: record.OnsetAt, OnsetEstimated: record.OnsetEstimated,
		IsNewStrokeSuspected: record.IsNewStrokeSuspected, IsEmergency: isEmergency(record), Findings: make([]FindingDTO, len(findings)),
		RecordedBy: care.ToAccountRef(record.Edges.Creator), RecordedAt: record.RecordedAt,
	}
	for i, it := range findings {
		dto.Findings[i] = FindingDTO{it.FactorCode, it.Value, it.BodyRegion, it.Grade, it.ExaminedOn.Format(time.DateOnly)}
	}
	if record.IsOutpatientFit != nil {
		dto.OutpatientFitness = &FitnessDTO{
			IsFit:         *record.IsOutpatientFit,
			Comorbidities: record.Comorbidities, CurrentMedicines: record.CurrentMedicines,
			DischargePaperFileID: record.DischargePaperFileID, DischargePaperIssuer: record.DischargePaperIssuer,
			DischargePaperDate: care.Day(record.DischargePaperDate), NoDischargePaperReason: record.DischargePaperMissingReason,
			DecidedBy: dto.RecordedBy, DecidedAt: record.RecordedAt,
		}
		if record.OutpatientFitReason != nil {
			dto.OutpatientFitness.Reason = *record.OutpatientFitReason
		}
	}
	assessment, err := assessmentOf(ctx, f.DB, record.ID)
	if err != nil {
		return ExaminationDTO{}, err
	}
	if assessment != nil {
		dto.NIHSS, dto.MRS, dto.Barthel = assessment.Nihss, assessment.Mrs, assessment.Barthel
		dto.TimeStage, dto.TimeStageSource = (*string)(assessment.TimeStage), (*string)(assessment.TimeStageSource)
		dto.ClinicalStage, dto.ClinicalStageStatus = (*string)(assessment.ClinicalStage), (*string)(assessment.ClinicalStageStatus)
		if dto.StageReason = assessment.ClinicalStageNote; dto.StageReason == nil {
			dto.StageReason = assessment.OverrideReason
		}
	}
	return dto, nil
}

func findingsOf(ctx context.Context, db *ent.Client, recordID uuid.UUID) ([]*ent.ClinicalFinding, error) {
	return db.ClinicalFinding.Query().Where(clinicalfinding.ClinicalRecordIDEQ(recordID)).
		Order(ent.Asc(clinicalfinding.FieldFactorCode, clinicalfinding.FieldID)).All(ctx)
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

type StageDecisionInput struct {
	rest.ID
	Body struct {
		Confirmed bool   `json:"confirmed"`
		Reason    string `json:"reason,omitempty" doc:"Required to reject"`
	}
}

func (f *Feature) decideStage(ctx context.Context, acc *ent.Account, in *StageDecisionInput) (*rest.Body[examinationBody], error) {
	id := in.ID.ID
	record, err := f.DB.ClinicalRecord.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	cs, err := f.Case(ctx, f.DB, record.EpisodeID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "clinical_record", id, approver)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(in.Body.Reason)
	wanted := stageassessment.ClinicalStageStatusConfirmed
	if !in.Body.Confirmed {
		wanted = stageassessment.ClinicalStageStatusRejected
		if reason == "" {
			return nil, rest.Invalid("reason", "Hãy ghi rõ lý do từ chối giai đoạn này.")
		}
	}

	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		latest, err := care.LatestExamination(ctx, db, cs.Episode.ID)
		if err != nil {
			return err
		}
		assessment, err := assessmentOf(ctx, db, id)
		if err != nil {
			return err
		}
		if latest.ID != id || assessment == nil || assessment.ClinicalStageStatus == nil {
			return rest.Refuse("wrong_state", "Lần khám này không có giai đoạn đề nghị nào cần quyết định.")
		}
		switch *assessment.ClinicalStageStatus {
		case wanted:
			return nil
		case stageassessment.ClinicalStageStatusProposed:
		default:
			return rest.Refuse("wrong_state", "Giai đoạn này đã được quyết định rồi.")
		}
		update := assessment.Update().SetClinicalStageStatus(wanted).SetConfirmedBy(acc.ID)
		if reason != "" {
			update.SetClinicalStageNote(reason)
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		if in.Body.Confirmed {
			err = f.afterNewStage(ctx, db, actor, cs, id)
		} else {
			err = f.Log(ctx, db, actor, cs, "stage.rejected", "clinical_record", id)
		}
		if err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "examination.stage_decided", Title: "Bác sĩ chính đã xem giai đoạn",
			Body: "Giai đoạn bạn đề nghị đã có quyết định. Mở ứng dụng để xem.",
		}, record.CreatedBy)
	})
	if err != nil {
		return nil, err
	}
	return f.showExamination(ctx, id)
}

// storeStage adds an examination that differs from the latest one only in its stage. Findings keep the day they were
// examined on.
func (f *Feature) storeStage(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, stage stageassessment.ClinicalStage, note string,
) (uuid.UUID, error) {
	latest, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if latest == nil {
		return uuid.Nil, errNotExamined()
	}
	record, err := db.ClinicalRecord.Create().
		SetEpisodeID(latest.EpisodeID).SetVersionNo(latest.VersionNo + 1).
		SetDiagnosis(latest.Diagnosis).SetIsStroke(latest.IsStroke).SetNillableStrokeType(latest.StrokeType).
		SetNillableAffectedSide(latest.AffectedSide).SetNillableOnsetAt(latest.OnsetAt).SetOnsetEstimated(latest.OnsetEstimated).
		SetIsNewStrokeSuspected(latest.IsNewStrokeSuspected).SetNillableMedicalHistory(latest.MedicalHistory).
		SetNillableIsOutpatientFit(latest.IsOutpatientFit).SetNillableOutpatientFitReason(latest.OutpatientFitReason).
		SetComorbidities(latest.Comorbidities).SetCurrentMedicines(latest.CurrentMedicines).
		SetNillableDischargePaperFileID(latest.DischargePaperFileID).SetNillableDischargePaperIssuer(latest.DischargePaperIssuer).
		SetNillableDischargePaperDate(latest.DischargePaperDate).SetNillableDischargePaperMissingReason(latest.DischargePaperMissingReason).
		SetCreatedBy(actor.Account.ID).SetRecordedAt(f.Now()).
		Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	findings, err := findingsOf(ctx, db, latest.ID)
	if err != nil {
		return uuid.Nil, err
	}
	err = db.ClinicalFinding.MapCreateBulk(findings, func(create *ent.ClinicalFindingCreate, i int) {
		it := findings[i]
		create.SetClinicalRecordID(record.ID).SetFactorCode(it.FactorCode).SetNillableBodyRegion(it.BodyRegion).
			SetValue(it.Value).SetNillableGrade(it.Grade).SetExaminedOn(it.ExaminedOn)
	}).Exec(ctx)
	if err != nil {
		return uuid.Nil, err
	}

	// Barthel stays with the assessment that measured it.
	create := db.StageAssessment.Create().SetEpisodeID(cs.Episode.ID).SetClinicalRecordID(record.ID).
		SetClinicalStage(stage).SetClinicalStageStatus(stageassessment.ClinicalStageStatusConfirmed).
		SetConfirmedBy(actor.Account.ID).SetCreatedBy(actor.Account.ID).SetRecordedAt(f.Now())
	if note != "" {
		create.SetClinicalStageNote(note)
	}
	before, err := assessmentOf(ctx, db, latest.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if before != nil {
		create.SetNillableNihss(before.Nihss).SetNillableMrs(before.Mrs).SetNillableTimeStage(before.TimeStage).
			SetNillableTimeStageSource(before.TimeStageSource).SetNillableOverrideReason(before.OverrideReason)
		isAuto := before.TimeStageSource != nil && *before.TimeStageSource == stageassessment.TimeStageSourceAuto
		if isAuto && latest.OnsetAt != nil {
			create.SetTimeStage(timeStage(*latest.OnsetAt, f.Now()))
		}
	}
	if err := create.Exec(ctx); err != nil {
		return uuid.Nil, err
	}
	return record.ID, f.afterNewStage(ctx, db, actor, cs, record.ID)
}

// timeStage counts how long ago the stroke began.
func timeStage(onset, now time.Time) stageassessment.TimeStage {
	from, today := care.DateOf(onset), care.DateOf(now)
	switch {
	case isFresh(onset, now):
		return stageassessment.TimeStageHyperacute
	case !today.After(care.AddMonths(from, 3)):
		return stageassessment.TimeStageEarlyRecovery
	case !today.After(care.AddMonths(from, 6)):
		return stageassessment.TimeStageLateRecovery
	default:
		return stageassessment.TimeStageChronic
	}
}

// afterNewStage: the roadmap rests on the stage, so its exercises are checked again and the doctor has to look at it.
func (f *Feature) afterNewStage(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, recordID uuid.UUID) error {
	if err := f.Log(ctx, db, actor, cs, "stage.changed", "clinical_record", recordID); err != nil {
		return err
	}
	if err := f.Recheck(ctx, db, cs.Episode.ID); err != nil {
		return err
	}
	running, err := care.ApprovedRoadmap(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if running != nil {
		if err := f.askForReview(ctx, db, running, "Giai đoạn lâm sàng đã đổi"); err != nil {
			return err
		}
	}
	therapists, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "examination.stage_changed", Title: "Giai đoạn đã đổi",
		Body: "Bác sĩ chính đã đổi giai đoạn của một người bệnh. Mở ứng dụng để xem.",
	}, therapists...)
}
