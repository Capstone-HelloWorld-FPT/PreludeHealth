// Package settings holds the numbers and choices the clinic decides. Each change adds a version.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicsetting"
	"preludehealth/backend/internal/platform/rest"
)

// maxCount is far above any sensible number, and low enough that adding it to a date never overflows.
const maxCount = 10_000

const (
	// Clinical settings change how patients are treated.
	Clinical = "clinical"
	// Technical settings change how the application works.
	Technical = "technical"

	// EffectMustSet: until somebody saves a value nothing applies, and there is nothing to suggest.
	EffectMustSet = "must_set"
	// EffectSuggested: nothing applies either, but the form is filled in to check and save.
	EffectSuggested = "suggested"
	// EffectDefault: the preset applies. Never used for a clinical number.
	EffectDefault = "default"
)

type Definition struct {
	Key    string
	Label  string
	Kind   string
	Effect string
	// Preset is an int, a bool or a string, or nil when there is nothing to suggest.
	Preset         any
	min, max, step int
	words          []string
}

func mustSet(key, label string) Definition {
	return Definition{Key: key, Label: label, Kind: Clinical, Effect: EffectMustSet, min: 1, max: maxCount, step: 1}
}

func suggested(key, label string, number int) Definition {
	d := mustSet(key, label)
	d.Effect, d.Preset = EffectSuggested, number
	return d
}

func technical(key, label string, number int) Definition {
	d := suggested(key, label, number)
	d.Kind, d.Effect = Technical, EffectDefault
	return d
}

func choice(key, label string, preset any, words ...string) Definition {
	return Definition{Key: key, Label: label, Kind: Clinical, Effect: EffectDefault, Preset: preset, words: words}
}

// signLevel is how serious a sign to stop training is. The emergency signs have no setting: they are always urgent.
func signLevel(symptom, label string, words ...string) Definition {
	return choice(SignLevelKey(symptom), "Mức của dấu hiệu: "+label, "attention", words...)
}

func SignLevelKey(symptom string) string { return "sign_level_" + symptom }

func (d Definition) between(lowest, highest, step int) Definition {
	d.min, d.max, d.step = lowest, highest, step
	return d
}

func (d Definition) onlySuggested() Definition {
	d.Effect = EffectSuggested
	return d
}

// All is every setting there is, in the order the settings screen shows them.
var All = []Definition{
	suggested("missed_sessions_limit", "Số buổi vắng liên tiếp thì báo", 3),
	suggested("reassess_after_absent_days", "Số ngày vắng thì phải lượng giá lại", 14),
	suggested("barthel_worsening_points", "Barthel giảm từ bao nhiêu điểm là xấu đi", 10).between(5, 100, 5),
	mustSet("caregiver_link_pending_days", "Số ngày chờ duyệt liên kết người nhà"),
	mustSet("waitlist_days", "Hạn danh sách chờ bác sĩ và KTV (ngày)"),
	mustSet("hours_change_report_days", "Hạn báo Sở Y tế khi chỉ đổi giờ làm (ngày)"),
	suggested("contact_attempts_min", "Số lần gọi người vắng, ít nhất", 3),
	suggested("contact_attempts_window_days", "Gọi người vắng trong bao nhiêu ngày", 7),
	suggested("absence_review_working_days", "Hạn bác sĩ xem xét người vắng (ngày làm việc)", 2),
	suggested("closure_approval_working_days", "Hạn Trưởng khoa duyệt đóng đợt (ngày làm việc)", 2),
	suggested("close_notice_days", "Báo trước khi đóng vì mất liên lạc (ngày)", 21),
	suggested("close_notice_unread_days", "Tin chưa xem bao nhiêu ngày thì gửi thư hoặc gọi", 10),
	suggested("stop_commitment_days", "Hạn ký cam kết xin dừng (ngày)", 14),
	suggested("discontinuation_notice_days", "Báo trước khi bác sĩ ngừng điều trị (ngày)", 14),
	suggested("continuation_days", "Khoảng mở đợt tiếp nối (ngày)", 90),
	suggested("home_follow_months_max", "Theo dõi tại nhà sau khi đóng đợt (tháng)", 6),
	suggested("follow_up_tolerance_days", "Khoảng tái khám cho phép (± ngày)", 3),
	suggested("follow_up_plan_alert_days", "Nhắc trước khi tuần tái khám chưa có ca (ngày)", 14),
	suggested("emergency_identity_months", "Hạn chờ danh tính của hồ sơ cấp cứu (tháng)", 1),
	suggested("skipped_days_limit", "Số ngày bỏ tập liên tiếp thì báo", 3),
	suggested("adherence_percent_min", "Tỉ lệ ngày tập tối thiểu trong 7 ngày (%)", 50).between(1, 100, 1),
	suggested("alert_urgent_accept_minutes", "Cảnh báo Khẩn cấp: hạn nhận (phút)", 5),
	suggested("alert_urgent_result_minutes", "Cảnh báo Khẩn cấp: hạn ghi kết quả (phút)", 30),
	suggested("alert_caution_accept_minutes", "Cảnh báo Chú ý: hạn nhận (phút)", 60),
	suggested("alert_caution_call_attempts", "Cảnh báo Chú ý: số lần gọi lại, ít nhất", 3),
	suggested("hospital_label_days", "Nằm viện bao lâu thì phải quyết định (ngày)", 30),
	suggested("video_max_seconds", "Video bài tập dài tối đa (giây)", 120),
	suggested("video_max_megabytes", "Video bài tập nặng tối đa (MB)", 100),
	suggested("evidence_max_days", "Tuổi tối đa của bằng chứng khi đổi giai đoạn (ngày)", 14),
	suggested("pending_reminder_working_days", "Nhắc bác sĩ khi việc còn chờ (ngày làm việc)", 2),
	suggested("late_change_hours", "Đổi lịch sát giờ thì lễ tân gọi (giờ)", 24),
	mustSet("training_systolic_min", "Huyết áp tâm thu thấp nhất để tập (mmHg)").between(50, 250, 1),
	mustSet("training_systolic_max", "Huyết áp tâm thu cao nhất để tập (mmHg)").between(50, 250, 1),
	mustSet("training_diastolic_max", "Huyết áp tâm trương cao nhất để tập (mmHg)").between(30, 150, 1),
	mustSet("training_pulse_min", "Mạch thấp nhất để tập (lần/phút)").between(30, 200, 1),
	mustSet("training_pulse_max", "Mạch cao nhất để tập (lần/phút)").between(30, 200, 1),
	suggested("slot_minutes", "Độ dài khung giờ (phút)", 30),
	suggested("slot_capacity", "Số người tối đa mỗi khung", 1),
	suggested("paper_mode_after_minutes", "Mất kết nối bao lâu thì chuyển sang giấy (phút)", 10),
	suggested("backfill_urgent_hours", "Hạn nhập bù việc an toàn sau sự cố (giờ)", 1),
	suggested("offline_exercise_hours", "Bài tập tải sẵn dùng được bao lâu (giờ)", 24),
	signLevel("fall", "Té ngã", "note", "attention", "urgent"),
	signLevel("pain", "Đau tăng", "note", "attention", "urgent"),
	signLevel("dizziness", "Chóng mặt", "note", "attention", "urgent"),
	signLevel("fatigue", "Mệt, mỏi hơn thường ngày", "note", "attention", "urgent"),
	// Nobody knows what it is, so somebody always has to look.
	signLevel("other", "Triệu chứng khác", "attention", "urgent"),
	choice("therapist_assigned_by", "Ai xếp KTV", "receptionist", "receptionist", "main_doctor"),
	choice("caution_exercises_at_home", "Cho tập bài Thận trọng ở nhà", false),
	choice("discharge_paper_required", "Bắt buộc có giấy ra viện", false),
	technical("login_failures_max", "Sai mật khẩu bao nhiêu lần thì tạm khóa", 5),
	technical("login_lock_minutes", "Tạm khóa đăng nhập bao lâu (phút)", 15),
	technical("staff_session_hours", "Phiên của nhân viên (giờ)", 12),
	technical("client_session_days", "Phiên của người bệnh, người nhà (ngày)", 30),
	technical("staff_idle_minutes", "Không thao tác thì khóa màn hình (phút)", 15),
	technical("closure_calendar_reminder_days", "Nhắc nhập lịch nghỉ năm sau trước (ngày)", 30),
	technical("terms_notice_days", "Báo trước khi đổi điều khoản (ngày)", 15).onlySuggested(),
	technical("complaint_answer_working_days", "Hạn trả lời khiếu nại (ngày làm việc)", 7),
	technical("file_link_minutes", "Hạn của đường dẫn mở file (phút)", 5),
}

// Choices are the words to choose from, or nothing for a number or a switch.
func (d Definition) Choices() []string { return append([]string{}, d.words...) }

// IsSwitch: it is on or off.
func (d Definition) IsSwitch() bool { return d.words == nil && d.max == 0 }

func Find(key string) (Definition, bool) {
	i := slices.IndexFunc(All, func(d Definition) bool { return d.Key == key })
	if i < 0 {
		return Definition{}, false
	}
	return All[i], true
}

// Problem says what the value must be, when it isn't that.
func (d Definition) Problem(value any) string {
	switch {
	case d.words != nil:
		if word, ok := value.(string); !ok || !slices.Contains(d.words, word) {
			return "Giá trị phải là một trong các lựa chọn: " + strings.Join(d.words, ", ") + "."
		}
	case d.IsSwitch():
		if _, ok := value.(bool); !ok {
			return "Giá trị phải là bật hoặc tắt (true/false)."
		}
	default:
		number, ok := value.(float64)
		if !ok || number != math.Trunc(number) || number < float64(d.min) || number > float64(d.max) || int(number)%d.step != 0 {
			if d.step > 1 {
				return fmt.Sprintf("Giá trị phải là số nguyên từ %d đến %d và là bội số của %d.", d.min, d.max, d.step)
			}
			return fmt.Sprintf("Giá trị phải là số nguyên từ %d đến %d.", d.min, d.max)
		}
	}
	return ""
}

// Latest is the version in force, or nil while nobody has saved one.
func Latest(ctx context.Context, client *ent.Client, key string) (*ent.ClinicSetting, error) {
	version, err := client.ClinicSetting.Query().Where(clinicsetting.KeyEQ(key)).
		Order(ent.Desc(clinicsetting.FieldVersionNo)).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return version, err
}

// Number returns the number in force. It refuses with setting_missing while nobody has saved one, unless it is a
// technical number with a default. It asks the database every time, so a change applies from the moment it is saved.
func Number(ctx context.Context, client *ent.Client, key string) (int, error) {
	return inForce[int](ctx, client, key)
}

// NumberIfSet returns false instead of refusing.
func NumberIfSet(ctx context.Context, client *ent.Client, key string) (int, bool, error) {
	number, err := Number(ctx, client, key)
	var refusal *rest.Refusal
	if errors.As(err, &refusal) && refusal.Code == "setting_missing" {
		return 0, false, nil
	}
	return number, err == nil, err
}

// Allows reads a switch.
func Allows(ctx context.Context, client *ent.Client, key string) (bool, error) {
	return inForce[bool](ctx, client, key)
}

// Word reads a choice between words.
func Word(ctx context.Context, client *ent.Client, key string) (string, error) {
	return inForce[string](ctx, client, key)
}

func inForce[T any](ctx context.Context, client *ent.Client, key string) (T, error) {
	var value T
	definition, ok := Find(key)
	if !ok {
		return value, fmt.Errorf("settings: there is no setting %q", key)
	}
	saved, err := Latest(ctx, client, key)
	if err != nil {
		return value, err
	}
	if saved != nil {
		return value, json.Unmarshal(saved.Value, &value)
	}
	if definition.Effect != EffectDefault {
		return value, rest.SettingMissing(key)
	}
	value, ok = definition.Preset.(T)
	if !ok {
		return value, fmt.Errorf("settings: %q isn't a %T", key, value)
	}
	return value, nil
}
