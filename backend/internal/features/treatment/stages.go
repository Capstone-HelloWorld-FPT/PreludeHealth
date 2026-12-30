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

type proposedStage struct {
	actor       care.Actor
	cs          *care.Case
	assessment  *ent.StageAssessment
	isConfirmed bool
	reason      string
}

func errNoProposedStage() error {
	return rest.Refuse("wrong_state", "Lần khám này không có giai đoạn đề nghị nào cần quyết định.")
}

func errStageDecided() error {
	return rest.Refuse("wrong_state", "Giai đoạn này đã được quyết định rồi.")
}

func (f *Feature) decideProposedStage(
	ctx context.Context, acc *ent.Account, in *StageDecisionInput, decide func(*ent.Client, proposedStage) (int64, error),
) (*rest.Body[examinationBody], error) {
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
	if !in.Body.Confirmed && reason == "" {
		return nil, rest.Invalid("reason", "Hãy ghi rõ lý do từ chối giai đoạn này.")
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
		if latest.ID != id || assessment == nil {
			return errNoProposedStage()
		}
		proposer, err := decide(db, proposedStage{actor, cs, assessment, in.Body.Confirmed, reason})
		if err != nil || proposer == 0 {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "examination.stage_decided", Title: "Bác sĩ chính đã xem giai đoạn",
			Body: "Giai đoạn bạn đề nghị đã có quyết định. Mở ứng dụng để xem.",
		}, proposer)
	})
	if err != nil {
		return nil, err
	}
	return f.showExamination(ctx, id)
}

func (f *Feature) decideStage(ctx context.Context, acc *ent.Account, in *StageDecisionInput) (*rest.Body[examinationBody], error) {
	return f.decideProposedStage(ctx, acc, in, func(db *ent.Client, it proposedStage) (int64, error) {
		assessment := it.assessment
		wanted := stageassessment.ClinicalStageStatusRejected
		if it.isConfirmed {
			wanted = stageassessment.ClinicalStageStatusConfirmed
		}
		if assessment.ClinicalStageStatus == nil {
			return 0, errNoProposedStage()
		}
		if *assessment.ClinicalStageStatus == wanted {
			return 0, nil
		}
		if *assessment.ClinicalStageStatus != stageassessment.ClinicalStageStatusProposed {
			return 0, errStageDecided()
		}

		stageBefore, err := care.ConfirmedStage(ctx, db, it.cs.Episode.ID)
		if err != nil {
			return 0, err
		}
		update := assessment.Update().SetClinicalStageStatus(wanted).SetConfirmedBy(acc.ID)
		if it.reason != "" {
			update.SetClinicalStageNote(it.reason)
		}
		if err := update.Exec(ctx); err != nil {
			return 0, err
		}
		proposer := assessment.CreatedBy
		if err := f.Log(ctx, db, it.actor, it.cs, "stage."+string(wanted), "clinical_record", in.ID.ID); err != nil {
			return 0, err
		}
		if !it.isConfirmed || stageBefore == *assessment.ClinicalStage {
			return proposer, nil
		}
		return proposer, f.afterNewStage(ctx, db, it.actor, it.cs, in.ID.ID, changedStages(false, true))
	})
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
		SetOnsetHourUnknown(latest.OnsetHourUnknown).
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
	isTimeChanged := false
	if before != nil {
		create.SetNillableNihss(before.Nihss).SetNillableMrs(before.Mrs).SetNillableTimeStage(before.TimeStage).
			SetNillableTimeStageSource(before.TimeStageSource).SetNillableOverrideReason(before.OverrideReason)
		isAuto := before.TimeStageSource != nil && *before.TimeStageSource == stageassessment.TimeStageSourceAuto
		if isAuto && latest.OnsetAt != nil {
			stageToday := timeStage(*latest.OnsetAt, latest.OnsetHourUnknown, f.Now())
			create.SetTimeStage(stageToday)
			isTimeChanged = *before.TimeStage != stageToday
		}
		if hasOpenTimeProposal(before) {
			create.SetNillableProposedTimeStage(before.ProposedTimeStage).
				SetNillableProposedTimeStageReason(before.ProposedTimeStageReason).
				SetNillableTimeStageStatus(before.TimeStageStatus).SetNillableTimeStageProposedBy(before.TimeStageProposedBy)
		}
	}
	if err := create.Exec(ctx); err != nil {
		return uuid.Nil, err
	}
	return record.ID, f.afterNewStage(ctx, db, actor, cs, record.ID, changedStages(isTimeChanged, true))
}

func changedStages(isTimeChanged, isClinicalChanged bool) string {
	switch {
	case isTimeChanged && isClinicalChanged:
		return "Giai đoạn lâm sàng và giai đoạn thời gian đã đổi"
	case isTimeChanged:
		return "Giai đoạn thời gian đã đổi"
	default:
		return "Giai đoạn lâm sàng đã đổi"
	}
}

// afterNewStage: the roadmap rests on the stage, so its exercises are checked again and the doctor has to look at it.
func (f *Feature) afterNewStage(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, recordID uuid.UUID, reviewReason string,
) error {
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
		if err := f.askForReview(ctx, db, running, reviewReason); err != nil {
			return err
		}
	}
	therapists, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "examination.stage_changed", Title: "Giai đoạn đã đổi",
		Body: "Giai đoạn của một người bệnh đã đổi. Mở ứng dụng để xem.",
	}, therapists...)
}
