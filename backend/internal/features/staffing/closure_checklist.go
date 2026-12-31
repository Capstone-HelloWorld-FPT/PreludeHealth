package staffing

import (
	"slices"
	"strings"
	"time"

	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// checklistItems are what a doctor goes through before ending a treatment as completed, in the order of the form.
var checklistItems = []struct{ Code, Label string }{
	{"final_assessment", "Đánh giá cuối"},
	{"goals", "Từng mục tiêu đã đặt"},
	{"home_exercises", "Bài tập tại nhà"},
	{"caregiver", "Người chăm sóc"},
	{"fast_113", "Dấu hiệu đột quỵ (FAST) và gọi 113"},
	{"follow_up", "Lịch tái khám"},
}

type ChecklistAnswer struct {
	Item          string `json:"item" enum:"final_assessment,goals,home_exercises,caregiver,fast_113,follow_up"`
	IsDone        bool   `json:"is_done"`
	MissingReason string `json:"missing_reason,omitempty" maxLength:"500" doc:"Why it wasn't done"`
}

// checkedList wants an answer to every item, and a reason for each one that is missing.
func checkedList(answers []ChecklistAnswer) ([]map[string]string, error) {
	out := make([]map[string]string, 0, len(checklistItems))
	for _, item := range checklistItems {
		at := slices.IndexFunc(answers, func(a ChecklistAnswer) bool { return a.Item == item.Code })
		if at < 0 {
			return nil, rest.Invalid("checklist", "Hãy trả lời đủ danh mục kiểm, gồm: "+item.Label+".")
		}
		missing := strings.TrimSpace(answers[at].MissingReason)
		if answers[at].IsDone {
			missing = ""
		} else if missing == "" {
			return nil, rest.Invalid("checklist", "Ghi lý do còn thiếu cho mục: "+item.Label+".")
		}
		out = append(out, map[string]string{"item": item.Code, "missing_reason": missing})
	}
	return out, nil
}

// followUpDay is nothing for the reasons after which the clinic doesn't expect the patient back.
func followUpDay(reason, day string, today time.Time) (*time.Time, error) {
	if day == "" {
		return nil, nil
	}
	if reason == "lost_contact" || reason == "deceased" || reason == "out_of_scope" {
		return nil, rest.Invalid("follow_up_on", "Lý do đóng này không đặt tái khám.")
	}
	on := care.ParseDay(day)
	if on.Before(today) {
		return nil, rest.Invalid("follow_up_on", "Ngày tái khám không được ở trong quá khứ.")
	}
	return &on, nil
}
