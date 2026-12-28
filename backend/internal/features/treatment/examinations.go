package treatment

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type examinationsBody struct {
	Examinations []ExaminationDTO `json:"examinations" doc:"Newest first"`
}

func (f *Feature) listExaminations(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[examinationsBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID, viewers...)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	records, err := f.DB.ClinicalRecord.Query().Where(clinicalrecord.EpisodeIDEQ(in.ID)).
		Order(ent.Desc(clinicalrecord.FieldVersionNo)).WithCreator().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ExaminationDTO, len(records))
	for i, record := range records {
		if out[i], err = f.examinationDTO(ctx, record); err != nil {
			return nil, err
		}
	}
	return rest.OK(examinationsBody{out})
}

type FindingInput struct {
	FactorCode string  `json:"factor_code" enum:"can_sit,keeps_balance,can_stand,follows_commands,arms_bear_weight,orthostatic_hypotension,unstable_heart_disease,unhealed_fracture"`
	Answer     string  `json:"answer" enum:"yes,no"`
	BodyRegion *string `json:"body_region,omitempty" enum:"arm,leg,trunk" doc:"Where the fracture is"`
}

type FitnessInput struct {
	IsFit                  bool     `json:"is_fit"`
	Reason                 string   `json:"reason" minLength:"1" pattern:"\\S" maxLength:"2000"`
	Comorbidities          []string `json:"comorbidities" maxItems:"50"`
	CurrentMedicines       []string `json:"current_medicines" maxItems:"50"`
	DischargePaperIssuer   string   `json:"discharge_paper_issuer,omitempty" maxLength:"200"`
	DischargePaperDate     string   `json:"discharge_paper_date,omitempty" format:"date"`
	NoDischargePaperReason string   `json:"no_discharge_paper_reason,omitempty" maxLength:"500"`
}

type ExamineInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID  `json:"client_key"`
		VisitID   *uuid.UUID `json:"visit_id,omitempty" doc:"The visit this completes. A covering doctor must name theirs"`
		Diagnosis string     `json:"diagnosis" minLength:"1" pattern:"\\S" maxLength:"2000"`
		IsStroke  bool       `json:"is_stroke" doc:"A stroke needs its onset, type, side and clinical stage"`

		OnsetAt        *time.Time `json:"onset_at,omitempty"`
		OnsetEstimated bool       `json:"onset_estimated,omitempty"`
		StrokeType     *string    `json:"stroke_type,omitempty" enum:"ischemic,hemorrhagic,unknown"`
		AffectedSide   *string    `json:"affected_side,omitempty" enum:"left,right,bilateral"`
		ClinicalStage  *string    `json:"clinical_stage,omitempty" enum:"flaccid,spastic,integration"`
		StageReason    string     `json:"stage_reason,omitempty" maxLength:"2000"`

		IsNewStrokeSuspected bool           `json:"is_new_stroke_suspected"`
		NIHSS                *int           `json:"nihss,omitempty" minimum:"0" maximum:"42"`
		MRS                  *int           `json:"mrs,omitempty" minimum:"0" maximum:"6"`
		Barthel              *int           `json:"barthel,omitempty" minimum:"0" maximum:"100" multipleOf:"5"`
		Findings             []FindingInput `json:"findings" doc:"What isn't listed is unknown"`
		OutpatientFitness    *FitnessInput  `json:"outpatient_fitness,omitempty" doc:"Only the main doctor decides it"`
	}
}

// examine stores a new version of the examination. What a covering doctor stages only waits for the main doctor.
func (f *Feature) examine(ctx context.Context, acc *ent.Account, in *ExamineInput) (*rest.Body[examinationBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.VisitsManage},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.VisitsManage})
	if err != nil {
		return nil, err
	}
	if err := f.checkExamination(ctx, actor, in); err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "examination.record", func(db *ent.Client) (uuid.UUID, error) {
		return f.storeExamination(ctx, db, actor, cs, in)
	})
	if err != nil {
		return nil, err
	}
	return f.showExamination(ctx, id)
}

func (f *Feature) checkExamination(ctx context.Context, actor care.Actor, in *ExamineInput) error {
	body := &in.Body
	if body.IsStroke {
		switch {
		case body.OnsetAt == nil:
			return rest.Invalid("onset_at", "Hãy ghi thời điểm khởi phát đột quỵ.")
		case body.OnsetAt.After(f.Now()):
			return rest.Invalid("onset_at", "Thời điểm khởi phát đột quỵ không được ở trong tương lai.")
		case body.StrokeType == nil:
			return rest.Invalid("stroke_type", "Hãy chọn thể đột quỵ.")
		case body.AffectedSide == nil:
			return rest.Invalid("affected_side", "Hãy chọn bên bị ảnh hưởng.")
		case body.ClinicalStage == nil:
			return rest.Invalid("clinical_stage", "Hãy chọn giai đoạn lâm sàng.")
		}
	}
	for i, finding := range body.Findings {
		if slices.ContainsFunc(body.Findings[:i], func(it FindingInput) bool { return it.FactorCode == finding.FactorCode }) {
			return rest.Invalid("findings", "Mỗi câu hỏi chỉ trả lời một lần.")
		}
	}
	if actor.Is(care.CoveringDoctor) && body.VisitID == nil {
		return rest.Invalid("visit_id", "Hãy chọn lịch khám bạn khám thay.")
	}

	fitness := body.OutpatientFitness
	if fitness == nil {
		return nil
	}
	if actor.Is(care.CoveringDoctor) {
		return rest.Invalid("outpatient_fitness", "Chỉ bác sĩ chính mới quyết định người bệnh có đủ điều kiện điều trị ngoại trú không.")
	}
	if fitness.DischargePaperDate != "" && care.ParseDay(fitness.DischargePaperDate).After(f.Today()) {
		return rest.Invalid("outpatient_fitness.discharge_paper_date", "Ngày này chưa đến.")
	}
	if !fitness.IsFit {
		return nil
	}
	if body.IsNewStrokeSuspected || body.IsStroke && isFresh(*body.OnsetAt, f.Now()) {
		return rest.Invalid("outpatient_fitness.is_fit", "Đây là tình huống khẩn cấp nên chưa an toàn để điều trị ngoại trú.")
	}
	if strings.TrimSpace(fitness.DischargePaperIssuer) != "" && fitness.DischargePaperDate != "" {
		return nil
	}
	isRequired, err := settings.Allows(ctx, f.DB, "discharge_paper_required")
	if err != nil {
		return err
	}
	if isRequired {
		return rest.Invalid("outpatient_fitness.discharge_paper_issuer", "Phòng khám yêu cầu giấy ra viện: hãy ghi nơi cấp và ngày cấp.")
	}
	if strings.TrimSpace(fitness.NoDischargePaperReason) == "" {
		return rest.Invalid("outpatient_fitness.no_discharge_paper_reason", "Hãy ghi lý do chưa có giấy ra viện.")
	}
	return nil
}

func isFresh(onset, now time.Time) bool { return now.Before(onset.Add(24 * time.Hour)) }

// isEmergency: a stroke that may be new, or that was less than a day old, belongs in a hospital. Only a later
// examination changes that.
func isEmergency(record *ent.ClinicalRecord) bool {
	return record.IsNewStrokeSuspected || record.IsStroke && record.OnsetAt != nil && isFresh(*record.OnsetAt, record.RecordedAt)
}

func (f *Feature) storeExamination(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *ExamineInput,
) (uuid.UUID, error) {
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	if err := cs.RequireOpen(); err != nil {
		return uuid.Nil, err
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
	versionNo := 1
	if latest != nil {
		versionNo = latest.VersionNo + 1
	}
	stageBefore, err := care.ConfirmedStage(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}

	create := db.ClinicalRecord.Create().SetEpisodeID(cs.Episode.ID).SetVersionNo(versionNo).SetNillableVisitID(body.VisitID).
		SetDiagnosis(strings.TrimSpace(body.Diagnosis)).SetIsStroke(body.IsStroke).
		SetIsNewStrokeSuspected(body.IsNewStrokeSuspected).SetCreatedBy(actor.Account.ID).SetRecordedAt(f.Now())
	if body.IsStroke {
		create.SetOnsetAt(*body.OnsetAt).SetOnsetEstimated(body.OnsetEstimated).
			SetStrokeType(clinicalrecord.StrokeType(*body.StrokeType)).SetAffectedSide(clinicalrecord.AffectedSide(*body.AffectedSide))
	}
	if fitness := body.OutpatientFitness; fitness != nil {
		create.SetIsOutpatientFit(fitness.IsFit).SetOutpatientFitReason(strings.TrimSpace(fitness.Reason)).
			SetComorbidities(withoutBlanks(fitness.Comorbidities)).SetCurrentMedicines(withoutBlanks(fitness.CurrentMedicines)).
			SetNillableDischargePaperIssuer(textOrNil(fitness.DischargePaperIssuer)).
			SetNillableDischargePaperMissingReason(textOrNil(fitness.NoDischargePaperReason))
		if fitness.DischargePaperDate != "" {
			create.SetDischargePaperDate(care.ParseDay(fitness.DischargePaperDate))
		}
	}
	record, err := create.Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	err = db.ClinicalFinding.MapCreateBulk(body.Findings, func(create *ent.ClinicalFindingCreate, i int) {
		it := body.Findings[i]
		create.SetClinicalRecordID(record.ID).SetFactorCode(it.FactorCode).SetValue(it.Answer).
			SetNillableBodyRegion(it.BodyRegion).SetExaminedOn(f.Today())
	}).Exec(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.storeAssessment(ctx, db, actor, record, in); err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "examination.recorded", "clinical_record", record.ID); err != nil {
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

	isProposed := actor.Is(care.CoveringDoctor)
	if body.IsStroke && !isProposed && stageBefore != "" && string(stageBefore) != *body.ClinicalStage {
		return record.ID, f.afterNewStage(ctx, db, actor, cs, record.ID)
	}
	if err := f.Recheck(ctx, db, cs.Episode.ID); err != nil || !isProposed {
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

// storeAssessment keeps the scores and the stage.
func (f *Feature) storeAssessment(
	ctx context.Context, db *ent.Client, actor care.Actor, record *ent.ClinicalRecord, in *ExamineInput,
) error {
	body := &in.Body
	create := db.StageAssessment.Create().SetEpisodeID(record.EpisodeID).SetClinicalRecordID(record.ID).
		SetNillableNihss(body.NIHSS).SetNillableMrs(body.MRS).SetNillableBarthel(body.Barthel).
		SetCreatedBy(actor.Account.ID).SetRecordedAt(record.RecordedAt)
	if body.IsStroke {
		create.SetTimeStage(timeStage(*body.OnsetAt, record.RecordedAt)).SetTimeStageSource(stageassessment.TimeStageSourceAuto).
			SetClinicalStage(stageassessment.ClinicalStage(*body.ClinicalStage)).
			SetNillableClinicalStageNote(textOrNil(body.StageReason))
		if actor.Is(care.CoveringDoctor) {
			create.SetClinicalStageStatus(stageassessment.ClinicalStageStatusProposed)
		} else {
			create.SetClinicalStageStatus(stageassessment.ClinicalStageStatusConfirmed).SetConfirmedBy(actor.Account.ID)
		}
	}
	return create.Exec(ctx)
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
