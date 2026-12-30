package treatment

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalfinding"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type FindingInput struct {
	FactorCode string  `json:"factor_code" maxLength:"50" doc:"One of the clinic's questions, see the specification"`
	Answer     string  `json:"answer" enum:"yes,no,graded" doc:"Only muscle_strength is graded"`
	BodyRegion *string `json:"body_region,omitempty" enum:"left_arm,right_arm,left_leg,right_leg,spine,pelvis,chest,head,arm,leg,trunk" doc:"arm, leg and trunk are only for a fracture whose exact place isn't recorded"`
	Grade      *int    `json:"grade,omitempty" minimum:"0" maximum:"5" doc:"Muscle strength 0 to 5, or the class of heart failure 1 to 4"`
}

type findingScope int

const (
	aboutPatient findingScope = iota
	aboutRegions
	aboutLimbs
	aboutArms
)

var (
	arms        = []string{"left_arm", "right_arm"}
	limbs       = []string{"left_arm", "right_arm", "left_leg", "right_leg"}
	bodyRegions = slices.Concat(limbs, []string{"spine", "pelvis", "chest", "head"})
)

var factors = map[string]findingScope{
	"can_sit":                     aboutPatient,
	"keeps_sitting_balance":       aboutPatient,
	"keeps_balance":               aboutPatient,
	"can_stand":                   aboutPatient,
	"follows_commands":            aboutPatient,
	"cooperates":                  aboutPatient,
	"arms_bear_weight":            aboutPatient,
	"extends_wrist_and_fingers":   aboutPatient,
	"cognitive_impairment":        aboutPatient,
	"controls_movement":           aboutPatient,
	"holds_posture":               aboutPatient,
	"headache_or_dizziness":       aboutPatient,
	"acute_illness_phase":         aboutPatient,
	"orthostatic_hypotension":     aboutPatient,
	"acute_myocardial_infarction": aboutPatient,
	"unstable_angina":             aboutPatient,
	"heart_failure":               aboutPatient,
	"hypertensive_crisis":         aboutPatient,
	"unstable_heart_disease":      aboutPatient,
	"shock":                       aboutPatient,
	"bleeding_risk":               aboutPatient,
	"acute_respiratory_failure":   aboutPatient,
	"severe_internal_disease":     aboutPatient,
	"spinal_deformity":            aboutPatient,
	"spinal_instability":          aboutPatient,
	"disc_herniation":             aboutPatient,
	"severe_osteoporosis":         aboutPatient,
	"pseudohypertrophic_atrophy":  aboutPatient,
	"nasopharyngeal_cancer":       aboutPatient,
	"electrode_allergy":           aboutPatient,

	"muscle_strength":   aboutLimbs,
	"spasticity":        aboutLimbs,
	"reduced_sensation": aboutLimbs,
	"arm_bears_weight":  aboutArms,

	"unhealed_fracture":      aboutRegions,
	"recent_injury":          aboutRegions,
	"unhealed_injury":        aboutRegions,
	"joint_dislocation":      aboutRegions,
	"joint_inflammation":     aboutRegions,
	"open_wound":             aboutRegions,
	"pressure_ulcer":         aboutRegions,
	"recent_surgery":         aboutRegions,
	"movement_may_harm":      aboutRegions,
	"bony_joint_block":       aboutRegions,
	"acute_movement_pain":    aboutRegions,
	"hematoma":               aboutRegions,
	"edema":                  aboutRegions,
	"protective_contracture": aboutRegions,
}

func checkFindings(findings []FindingInput) error {
	type place struct{ factor, region string }
	answered := map[place]bool{}
	firstAnswers := map[string]string{}
	for i, finding := range findings {
		field := func(name string) string { return fmt.Sprintf("findings[%d].%s", i, name) }
		scope, isKnown := factors[finding.FactorCode]
		if !isKnown {
			return rest.Invalid(field("factor_code"), "Không có mục khám này.")
		}
		isGraded := finding.Answer == "graded"
		if isGraded != (finding.FactorCode == "muscle_strength") {
			return rest.Invalid(field("answer"), "Câu trả lời không đúng với mục khám này.")
		}
		if !hasRightRegion(finding, scope) {
			return rest.Invalid(field("body_region"), "Hãy chọn đúng vùng cơ thể cho mục khám này.")
		}
		if !hasRightGrade(finding) {
			return rest.Invalid(field("grade"), "Bậc không đúng với mục khám này.")
		}

		at := place{finding.FactorCode, care.Or0(finding.BodyRegion)}
		firstAnswer, isAnswered := firstAnswers[finding.FactorCode]
		contradictsItself := scope == aboutRegions && isAnswered && firstAnswer != finding.Answer
		if answered[at] || contradictsItself {
			return rest.Invalid("findings", "Mỗi câu hỏi chỉ trả lời một lần.")
		}
		answered[at] = true
		firstAnswers[finding.FactorCode] = finding.Answer
	}
	return nil
}

func hasRightRegion(finding FindingInput, scope findingScope) bool {
	hasRegion := finding.BodyRegion != nil
	switch scope {
	case aboutLimbs:
		return hasRegion && slices.Contains(limbs, *finding.BodyRegion)
	case aboutArms:
		return hasRegion && slices.Contains(arms, *finding.BodyRegion)
	case aboutRegions:
		if finding.Answer == "no" {
			return !hasRegion
		}
		if !hasRegion {
			return false
		}
		isRough := slices.Contains([]string{"arm", "leg", "trunk"}, *finding.BodyRegion)
		return slices.Contains(bodyRegions, *finding.BodyRegion) || isRough && finding.FactorCode == "unhealed_fracture"
	default:
		return !hasRegion
	}
}

func hasRightGrade(finding FindingInput) bool {
	hasGrade := finding.Grade != nil
	switch {
	case finding.FactorCode == "muscle_strength":
		return hasGrade && *finding.Grade >= 0 && *finding.Grade <= 5
	case finding.FactorCode == "heart_failure" && finding.Answer == "yes":
		return !hasGrade || *finding.Grade >= 1 && *finding.Grade <= 4
	default:
		return !hasGrade
	}
}

func (f *Feature) storeFindings(ctx context.Context, db *ent.Client, recordID uuid.UUID, findings []FindingInput) error {
	return db.ClinicalFinding.MapCreateBulk(findings, func(create *ent.ClinicalFindingCreate, i int) {
		finding := findings[i]
		create.SetClinicalRecordID(recordID).SetFactorCode(finding.FactorCode).SetValue(finding.Answer).
			SetNillableBodyRegion(finding.BodyRegion).SetNillableGrade(finding.Grade).SetExaminedOn(f.Today())
	}).Exec(ctx)
}

func findingsOf(ctx context.Context, db *ent.Client, recordID uuid.UUID) ([]*ent.ClinicalFinding, error) {
	return db.ClinicalFinding.Query().Where(clinicalfinding.ClinicalRecordIDEQ(recordID)).
		Order(ent.Asc(clinicalfinding.FieldFactorCode, clinicalfinding.FieldID)).All(ctx)
}
