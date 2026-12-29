package exercises

import (
	"slices"
	"strings"

	"preludehealth/backend/internal/platform/care"
)

type truth int

const (
	no truth = iota
	unknown
	yes
)

type evidence struct {
	factor, region, value string
	grade                 *int
}

// condition is something the guideline names, and how an examination answers it.
type condition struct {
	reason string
	check  func(examined state, limb string) (truth, []evidence)
}

var questions = map[string]string{
	"acute_illness_phase":         "Đang trong giai đoạn cấp của bệnh",
	"acute_movement_pain":         "Đau nhói khi cử động",
	"acute_myocardial_infarction": "Nhồi máu cơ tim cấp",
	"acute_respiratory_failure":   "Suy hô hấp cấp",
	"arm_bears_weight":            "Tay chịu được lực",
	"bleeding_risk":               "Nguy cơ chảy máu",
	"bony_joint_block":            "Khối xương làm hạn chế khớp",
	"can_sit":                     "Tự ngồi được",
	"can_stand":                   "Đứng được",
	"clinical_stage":              "Giai đoạn lâm sàng đã xác nhận",
	"cognitive_impairment":        "Rối loạn hoặc suy giảm nhận thức",
	"controls_movement":           "Điều khiển được cử động",
	"cooperates":                  "Hợp tác khi tập",
	"disc_herniation":             "Thoát vị đĩa đệm",
	"edema":                       "Phù mô mềm",
	"electrode_allergy":           "Dị ứng điện cực",
	"extends_wrist_and_fingers":   "Bên liệt duỗi được cổ tay 20 độ và ngón tay 10 độ",
	"follows_commands":            "Làm theo được hướng dẫn",
	"headache_or_dizziness":       "Đau đầu, chóng mặt",
	"heart_failure":               "Suy tim và độ suy tim",
	"hematoma":                    "Máu tụ",
	"holds_posture":               "Giữ được tư thế cần cho bài tập",
	"hypertensive_crisis":         "Cơn tăng huyết áp",
	"joint_dislocation":           "Trật khớp chưa xử trí",
	"joint_inflammation":          "Khớp viêm, lao khớp, tràn dịch hoặc tràn máu",
	"keeps_balance":               "Giữ được thăng bằng",
	"keeps_sitting_balance":       "Giữ thăng bằng khi ngồi",
	"movement_may_harm":           "Cử động có thể gây tổn thương thêm",
	"muscle_strength":             "Cơ lực",
	"nasopharyngeal_cancer":       "Ung thư vòm họng tiến triển",
	"onset_at":                    "Ngày giờ khởi phát",
	"open_wound":                  "Vết thương chưa liền",
	"orthostatic_hypotension":     "Hạ huyết áp khi đứng",
	"pressure_ulcer":              "Loét do tì đè",
	"protective_contracture":      "Co cứng đang giúp giữ vững khớp",
	"pseudohypertrophic_atrophy":  "Teo cơ giả phì đại",
	"recent_injury":               "Chấn thương mới trong 1–2 ngày",
	"recent_surgery":              "Mới mổ",
	"reduced_sensation":           "Giảm cảm giác",
	"severe_internal_disease":     "Bệnh nội khoa nặng chưa kiểm soát",
	"severe_osteoporosis":         "Nghi loãng xương nặng",
	"shock":                       "Choáng, trụy tim mạch",
	"spasticity":                  "Co cứng",
	"spinal_deformity":            "Vẹo cột sống hoặc gù lưng",
	"spinal_instability":          "Nguy cơ trật cột sống",
	"unhealed_fracture":           "Gãy xương chưa liền",
	"unhealed_injury":             "Chấn thương chưa bình phục",
	"unstable_angina":             "Đau thắt ngực không ổn định",
	"unstable_heart_disease":      "Bệnh tim chưa ổn định",
}

var limbNames = map[string]string{
	"left_arm": "tay trái", "right_arm": "tay phải", "left_leg": "chân trái", "right_leg": "chân phải",
}

func unanswered(factor, region string) evidence {
	return evidence{factor: factor, region: region, value: care.UnknownValue}
}

func (c condition) causes(examined state, limb string, whenHolds, whenUnknown care.CauseKind) []care.FitCause {
	holds, found := c.check(examined, limb)
	if holds == no {
		return nil
	}
	causes := make([]care.FitCause, len(found))
	for i, it := range found {
		kind, reason := whenHolds, onLimbNamed(c.reason, limb)
		if holds == unknown {
			kind, reason = whenUnknown, onLimbNamed("Chưa rõ: "+questions[it.factor], it.region)+"."
		}
		causes[i] = care.FitCause{
			Kind: kind, Reason: reason, FactorCode: it.factor, BodyRegion: it.region, Value: it.value, Grade: it.grade,
		}
	}
	return causes
}

func onLimbNamed(reason, region string) string {
	name, isLimb := limbNames[region]
	if !isLimb || strings.Contains(reason, name) {
		return reason
	}
	return reason + " (" + name + ")"
}

func reasonsOf(conditions []condition) []string {
	reasons := []string{}
	for _, c := range conditions {
		if !slices.Contains(reasons, c.reason) {
			reasons = append(reasons, c.reason)
		}
	}
	return reasons
}
