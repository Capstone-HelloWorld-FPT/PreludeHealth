package treatment

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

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
