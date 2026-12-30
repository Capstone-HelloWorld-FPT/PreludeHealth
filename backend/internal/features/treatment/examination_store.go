package treatment

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

func (f *Feature) storeExamination(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *ExamineInput,
) (uuid.UUID, error) {
	if in.isEmergency(f.Now()) {
		ctx = audit.MayWait(ctx)
	}
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	if err := cs.RequireOpen(); err != nil {
		return uuid.Nil, err
	}
	if !in.isEmergency(f.Now()) {
		if err := f.requireAssessed(ctx, db, cs); err != nil {
			return uuid.Nil, err
		}
	}
	body := &in.Body
	if body.VisitID != nil {
		if err := f.completeVisit(ctx, db, actor, cs, *body.VisitID); err != nil {
			return uuid.Nil, err
		}
	}
	latest, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if body.IsDiagnosisOnly && latest != nil {
		return uuid.Nil, rest.Refuse("wrong_state", "Đợt điều trị này đã có lần khám. Hãy chỉ định lượng giá theo lần khám đó.")
	}
	versionNo := 1
	var previous *ent.StageAssessment
	if latest != nil {
		versionNo = latest.VersionNo + 1
		if previous, err = assessmentOf(ctx, db, latest.ID); err != nil {
			return uuid.Nil, err
		}
	}
	stageBefore, err := care.ConfirmedStage(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}

	create := db.ClinicalRecord.Create().SetEpisodeID(cs.Episode.ID).SetVersionNo(versionNo).SetNillableVisitID(body.VisitID).
		SetIsViewTracked(true).
		SetDiagnosis(strings.TrimSpace(body.Diagnosis)).SetIsStroke(body.IsStroke).
		SetIsNewStrokeSuspected(body.IsNewStrokeSuspected).SetCreatedBy(actor.Account.ID).SetRecordedAt(f.Now())
	var staging timeStaging
	if body.IsStroke {
		create.SetNillableStrokeType((*clinicalrecord.StrokeType)(body.StrokeType)).
			SetNillableAffectedSide((*clinicalrecord.AffectedSide)(body.AffectedSide))
	}
	hasOnset := body.IsStroke && body.OnsetAt != nil
	if hasOnset {
		staging = stagingOf(in, actor, latest, previous, f.Now())
		create.SetOnsetAt(in.onset()).SetOnsetHourUnknown(body.OnsetHourUnknown).SetOnsetEstimated(body.OnsetEstimated)
	}
	if body.OutpatientFitness != nil {
		if paperID := body.OutpatientFitness.DischargePaperFileID; paperID != nil {
			if err := f.checkDischargePaperFile(ctx, db, actor, cs, *paperID); err != nil {
				return uuid.Nil, err
			}
		}
		setFitness(create, body.OutpatientFitness)
	}
	record, err := create.Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.storeFindings(ctx, db, record.ID, body.Findings); err != nil {
		return uuid.Nil, err
	}
	assessment, err := f.storeAssessment(ctx, db, actor, record, in, staging)
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "examination.recorded", "clinical_record", record.ID); err != nil {
		return uuid.Nil, err
	}
	if isEmergency(record) {
		if err := f.announceEmergency(ctx, db, actor, cs, record); err != nil {
			return uuid.Nil, err
		}
	}
	if err := f.logAssessment(ctx, db, actor, cs, assessment); err != nil {
		return uuid.Nil, err
	}
	// Only the main doctor can say so, see checkExamination.
	if cs.Episode.HospitalizedAt != nil && body.OutpatientFitness != nil && body.OutpatientFitness.IsFit {
		if err := db.TreatmentEpisode.UpdateOneID(cs.Episode.ID).ClearHospitalizedAt().Exec(ctx); err != nil {
			return uuid.Nil, err
		}
		if err := f.Log(ctx, db, actor, cs, "episode.hospital_stay_ended", "episode", cs.Episode.ID); err != nil {
			return uuid.Nil, err
		}
	}

	isCovering := actor.Is(care.CoveringDoctor)
	hadTimeStage := previous != nil && previous.TimeStage != nil
	isTimeChanged := body.IsStroke && hadTimeStage && *previous.TimeStage != staging.stage
	isClinicalChanged := body.IsStroke && !isCovering && stageBefore != "" && string(stageBefore) != *body.ClinicalStage
	if isTimeChanged || isClinicalChanged {
		err = f.afterNewStage(ctx, db, actor, cs, record.ID, changedStages(isTimeChanged, isClinicalChanged))
	} else {
		err = f.Recheck(ctx, db, cs.Episode.ID)
	}
	if err != nil || !isCovering {
		return record.ID, err
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	return record.ID, f.Tell(ctx, db, care.Notice{
		Type: "examination.covered", Title: "Bác sĩ khám thay đã khám xong",
		Body: "Một người bệnh của bạn đã được khám. Mở ứng dụng để xem.",
	}, doctor)
}

func (f *Feature) requireAssessed(ctx context.Context, db *ent.Client, cs *care.Case) error {
	if err := cs.LockPatient(ctx, db); err != nil {
		return err
	}
	maker, err := f.DecisionMakers.For(ctx, db, cs.Patient.ID)
	if err != nil {
		return err
	}
	if maker.IsCapacityPending {
		return rest.Refuse("capacity_pending", "Hãy đánh giá khả năng tự quyết của người bệnh trước khi ghi lần khám.")
	}
	return nil
}

// storeAssessment keeps the scores and the stage.
func (f *Feature) storeAssessment(
	ctx context.Context, db *ent.Client, actor care.Actor, record *ent.ClinicalRecord, in *ExamineInput, staging timeStaging,
) (*ent.StageAssessment, error) {
	body := &in.Body
	create := db.StageAssessment.Create().SetEpisodeID(record.EpisodeID).SetClinicalRecordID(record.ID).
		SetNillableNihss(body.NIHSS).SetNillableMrs(body.MRS).SetNillableBarthel(body.Barthel).SetNillableFim(body.FIM).
		SetCreatedBy(actor.Account.ID).SetRecordedAt(record.RecordedAt)
	if staging.stage != "" {
		create.SetTimeStage(staging.stage).SetTimeStageSource(stageassessment.TimeStageSourceAuto)
		if staging.overrideReason != "" {
			create.SetTimeStageSource(stageassessment.TimeStageSourceOverride).SetOverrideReason(staging.overrideReason)
		}
		if staging.proposed != nil {
			create.SetProposedTimeStage(*staging.proposed).SetProposedTimeStageReason(staging.proposedReason).
				SetTimeStageStatus(stageassessment.TimeStageStatusProposed).SetTimeStageProposedBy(actor.Account.ID)
		}
	}
	if body.IsStroke && body.ClinicalStage != nil {
		create.SetClinicalStage(stageassessment.ClinicalStage(*body.ClinicalStage)).
			SetClinicalStageNote(strings.TrimSpace(body.StageReason))
		if actor.Is(care.CoveringDoctor) {
			create.SetClinicalStageStatus(stageassessment.ClinicalStageStatusProposed)
		} else {
			create.SetClinicalStageStatus(stageassessment.ClinicalStageStatusConfirmed).SetConfirmedBy(actor.Account.ID)
		}
	}
	return create.Save(ctx)
}

func (f *Feature) logAssessment(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, assessment *ent.StageAssessment,
) error {
	if assessment.Barthel != nil {
		if err := f.Log(ctx, db, actor, cs, "barthel.recorded", "stage_assessment", assessment.ID); err != nil {
			return err
		}
	}
	var actions []string
	if assessment.ClinicalStageStatus != nil {
		actions = append(actions, "stage."+string(*assessment.ClinicalStageStatus))
	}
	if isOverridden(assessment) && !actor.Is(care.CoveringDoctor) {
		actions = append(actions, "time_stage.overridden")
	}
	if assessment.ProposedTimeStage != nil {
		actions = append(actions, "time_stage.proposed")
	}
	for _, action := range actions {
		if err := f.Log(ctx, db, actor, cs, action, "clinical_record", *assessment.ClinicalRecordID); err != nil {
			return err
		}
	}
	return nil
}

// completeVisit ends the visit that the patient is here for.
func (f *Feature) completeVisit(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, id uuid.UUID) error {
	v, err := db.Visit.Query().Where(visit.IDEQ(id)).ForUpdate().Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	// A first visit may have been booked before the episode was opened.
	isOfEpisode := err == nil && v.PatientID == cs.Patient.ID && (v.EpisodeID == nil || *v.EpisodeID == cs.Episode.ID)
	if !isOfEpisode || actor.Is(care.CoveringDoctor) && care.Or0(v.CoveringDoctorID) != actor.Account.ID {
		return rest.Invalid("visit_id", "Hãy chọn lịch khám của người bệnh này.")
	}
	if v.Status != visit.StatusCheckedIn {
		return rest.Refuse("wrong_state", "Người bệnh chưa được tiếp nhận vào lịch khám này.")
	}
	if err := v.Update().SetStatus(visit.StatusCompleted).SetEpisodeID(cs.Episode.ID).Exec(ctx); err != nil {
		return err
	}
	return f.Log(ctx, db, actor, cs, "visit.completed", "visit", id)
}

func textOrNil(text string) *string {
	if text = strings.TrimSpace(text); text == "" {
		return nil
	}
	return &text
}

func withoutBlanks(lines []string) []string {
	kept := []string{}
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}
	return kept
}
