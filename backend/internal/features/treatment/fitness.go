package treatment

import (
	"context"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type FitnessInput struct {
	IsFit                  bool     `json:"is_fit"`
	Reason                 string   `json:"reason" minLength:"1" pattern:"\\S" maxLength:"2000"`
	Comorbidities          []string `json:"comorbidities" maxItems:"50" doc:"Empty when there are none"`
	CurrentMedicines       []string `json:"current_medicines" maxItems:"50" doc:"Empty when there are none"`
	DischargePaperIssuer   string   `json:"discharge_paper_issuer,omitempty" maxLength:"200"`
	DischargePaperDate     string   `json:"discharge_paper_date,omitempty" format:"date"`
	NoDischargePaperReason string   `json:"no_discharge_paper_reason,omitempty" maxLength:"500"`
}

func (f *Feature) checkFitness(ctx context.Context, actor care.Actor, in *ExamineInput) error {
	body := &in.Body
	fitness := body.OutpatientFitness
	if fitness == nil {
		return nil
	}
	if actor.Is(care.CoveringDoctor) {
		return rest.Invalid("outpatient_fitness", "Chỉ bác sĩ chính mới quyết định người bệnh có đủ điều kiện điều trị ngoại trú không.")
	}
	if !isAnswered(fitness.Comorbidities) {
		return rest.Invalid("outpatient_fitness.comorbidities", "Hãy ghi bệnh nền hoặc chọn Không có.")
	}
	if !isAnswered(fitness.CurrentMedicines) {
		return rest.Invalid("outpatient_fitness.current_medicines", "Hãy ghi thuốc đang dùng hoặc chọn Không có.")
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

func isAnswered(lines []string) bool {
	if lines == nil {
		return false
	}
	return len(lines) == 0 || len(withoutBlanks(lines)) > 0
}

func setFitness(create *ent.ClinicalRecordCreate, fitness *FitnessInput) {
	create.SetIsOutpatientFit(fitness.IsFit).SetOutpatientFitReason(strings.TrimSpace(fitness.Reason)).
		SetComorbidities(withoutBlanks(fitness.Comorbidities)).SetCurrentMedicines(withoutBlanks(fitness.CurrentMedicines)).
		SetNillableDischargePaperIssuer(textOrNil(fitness.DischargePaperIssuer)).
		SetNillableDischargePaperMissingReason(textOrNil(fitness.NoDischargePaperReason))
	if fitness.DischargePaperDate != "" {
		create.SetDischargePaperDate(care.ParseDay(fitness.DischargePaperDate))
	}
}

func fitnessInForce(ctx context.Context, db *ent.Client, episode *ent.TreatmentEpisode) (*ent.ClinicalRecord, error) {
	examinations, err := db.ClinicalRecord.Query().Where(clinicalrecord.EpisodeIDEQ(episode.ID)).
		Order(ent.Desc(clinicalrecord.FieldVersionNo)).All(ctx)
	if err != nil {
		return nil, err
	}
	return fitnessAmong(episode, examinations), nil
}

func fitnessAmong(episode *ent.TreatmentEpisode, examinations []*ent.ClinicalRecord) *ent.ClinicalRecord {
	if episode.HospitalizedAt != nil {
		return nil
	}
	for _, examination := range examinations {
		if isEmergency(examination) {
			return nil
		}
		if examination.IsOutpatientFit != nil {
			return examination
		}
	}
	return nil
}

// requireFit returns the latest examination, if the patient may be treated here at all.
func requireFit(ctx context.Context, db *ent.Client, episode *ent.TreatmentEpisode) (*ent.ClinicalRecord, error) {
	examination, err := care.LatestExamination(ctx, db, episode.ID)
	if err != nil {
		return nil, err
	}
	decided, err := fitnessInForce(ctx, db, episode)
	if err != nil {
		return nil, err
	}
	switch {
	case examination == nil:
		return nil, errNotExamined()
	case !examination.IsStroke:
		return nil, rest.Refuse("not_stroke", "Chẩn đoán không phải là đột quỵ.")
	case isEmergency(examination):
		return nil, rest.Refuse("new_stroke_suspected", "Ở lần khám gần nhất có nghi ngờ đột quỵ mới hoặc mới khởi phát chưa đầy 24 giờ.")
	case decided == nil:
		return nil, rest.Refuse("not_outpatient_fit", "Chưa có bác sĩ xác nhận người bệnh đủ điều kiện điều trị ngoại trú.")
	case !*decided.IsOutpatientFit:
		return nil, rest.Refuse("not_outpatient_fit", "Bác sĩ chính kết luận người bệnh chưa đủ điều kiện điều trị ngoại trú.")
	}
	return examination, nil
}

func errNotExamined() error {
	return rest.Refuse("missing_data", "Người bệnh chưa được khám.")
}
