package treatment

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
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

		OnsetAt           *time.Time `json:"onset_at,omitempty"`
		OnsetHourUnknown  bool       `json:"onset_hour_unknown,omitempty" doc:"Only the day of onset_at is known"`
		OnsetEstimated    bool       `json:"onset_estimated,omitempty"`
		StrokeType        *string    `json:"stroke_type,omitempty" enum:"ischemic,hemorrhagic,unknown"`
		AffectedSide      *string    `json:"affected_side,omitempty" enum:"left,right,bilateral"`
		ClinicalStage     *string    `json:"clinical_stage,omitempty" enum:"flaccid,spastic,integration"`
		StageReason       string     `json:"stage_reason,omitempty" maxLength:"2000" doc:"Why this clinical stage. Required for a stroke"`
		TimeStageOverride *string    `json:"time_stage_override,omitempty" enum:"early_recovery,late_recovery,chronic" doc:"Replaces the stage counted from the onset. A covering doctor only proposes it"`
		TimeStageReason   string     `json:"time_stage_reason,omitempty" maxLength:"2000" doc:"Required with time_stage_override"`

		IsDiagnosisOnly bool `json:"is_diagnosis_only,omitempty" doc:"The first examination has only begun, and an assessment is ordered already. Only the main doctor may leave out what a stroke needs"`

		IsNewStrokeSuspected bool           `json:"is_new_stroke_suspected"`
		NIHSS                *int           `json:"nihss,omitempty" minimum:"0" maximum:"42"`
		MRS                  *int           `json:"mrs,omitempty" minimum:"0" maximum:"6"`
		Barthel              *int           `json:"barthel,omitempty" minimum:"0" maximum:"100" multipleOf:"5"`
		FIM                  *int           `json:"fim,omitempty" minimum:"18" maximum:"126" doc:"Only together with barthel"`
		Findings             []FindingInput `json:"findings" maxItems:"200" doc:"What isn't listed is unknown"`
		OutpatientFitness    *FitnessInput  `json:"outpatient_fitness,omitempty" doc:"Only the main doctor decides it"`
	}
}

func (in *ExamineInput) onset() time.Time {
	if in.Body.OnsetHourUnknown {
		return care.StartOf(care.DateOf(*in.Body.OnsetAt))
	}
	return *in.Body.OnsetAt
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
	if err := checkStroke(in, f.Now()); err != nil {
		return err
	}
	if err := checkDiagnosisOnly(in, actor); err != nil {
		return err
	}
	if body.FIM != nil && body.Barthel == nil {
		return rest.Invalid("barthel", "Hãy chấm điểm Barthel cùng với FIM.")
	}
	if err := checkFindings(body.Findings); err != nil {
		return err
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
	if body.IsNewStrokeSuspected || body.IsStroke && isFresh(in.onset(), body.OnsetHourUnknown, f.Now()) {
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

func checkDiagnosisOnly(in *ExamineInput, actor care.Actor) error {
	body := &in.Body
	if !body.IsDiagnosisOnly {
		return nil
	}
	if actor.Is(care.CoveringDoctor) {
		return rest.Invalid("is_diagnosis_only", "Chỉ bác sĩ chính lưu riêng phần chẩn đoán được.")
	}
	if body.VisitID != nil || body.OutpatientFitness != nil {
		return rest.Invalid("is_diagnosis_only", "Hãy khám xong trước khi hoàn tất lịch khám hoặc quyết định điều trị ngoại trú.")
	}
	return nil
}

func checkStroke(in *ExamineInput, now time.Time) error {
	body := &in.Body
	hasOverride := body.TimeStageOverride != nil
	mayLeaveOut := body.IsDiagnosisOnly
	hasClinicalStage := body.ClinicalStage != nil
	if !body.IsStroke {
		if hasOverride {
			return rest.Invalid("time_stage_override", "Chỉ ghi đè được khi chẩn đoán là đột quỵ.")
		}
		return nil
	}
	switch {
	case body.OnsetAt == nil && (!mayLeaveOut || hasOverride):
		return rest.Invalid("onset_at", "Hãy ghi thời điểm khởi phát đột quỵ.")
	case body.OnsetAt != nil && in.onset().After(now):
		return rest.Invalid("onset_at", "Thời điểm khởi phát đột quỵ không được ở trong tương lai.")
	case body.StrokeType == nil && !mayLeaveOut:
		return rest.Invalid("stroke_type", "Hãy chọn thể đột quỵ.")
	case body.AffectedSide == nil && !mayLeaveOut:
		return rest.Invalid("affected_side", "Hãy chọn bên bị ảnh hưởng.")
	case !hasClinicalStage && !mayLeaveOut:
		return rest.Invalid("clinical_stage", "Hãy chọn giai đoạn lâm sàng.")
	case hasClinicalStage && strings.TrimSpace(body.StageReason) == "":
		return rest.Invalid("stage_reason", "Hãy ghi lý do chọn giai đoạn lâm sàng.")
	case hasOverride && strings.TrimSpace(body.TimeStageReason) == "":
		return rest.Invalid("time_stage_reason", "Hãy ghi lý do ghi đè giai đoạn thời gian.")
	}
	return nil
}

// isEmergency: a stroke that may be new, or that was less than a day old, belongs in a hospital. Only a later
// examination changes that.
func isEmergency(record *ent.ClinicalRecord) bool {
	if record.IsNewStrokeSuspected {
		return true
	}
	hasOnset := record.IsStroke && record.OnsetAt != nil
	return hasOnset && isFresh(*record.OnsetAt, record.OnsetHourUnknown, record.RecordedAt)
}
