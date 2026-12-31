package staffing

import (
	"context"
	"fmt"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type closureForm struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	CacheControl       string `header:"Cache-Control"`
	Body               []byte
}

// exportClosure is the paper form of the last attempt to end a treatment, for the clinic's medical record.
func (f *Feature) exportClosure(ctx context.Context, acc *ent.Account, in *rest.ID) (*closureForm, error) {
	cs, err := f.Case(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "episode", cs.Episode.ID, closer, closureJudge)
	if err != nil {
		return nil, err
	}
	closure, err := f.lastClosure(ctx, cs.Episode.ID)
	if err != nil {
		return nil, err
	}
	dto := closure.Body.Closure
	if dto == nil {
		return nil, rest.Refuse("wrong_state", "Đợt điều trị này chưa có phiếu đóng.")
	}
	if err := f.Log(ctx, f.DB, actor, cs, "episode.closure_form_exported", "episode_closure", dto.ID); err != nil {
		return nil, err
	}

	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("PHIẾU ĐÓNG ĐỢT ĐIỀU TRỊ")
	line("Người bệnh: %s", dto.Patient.FullName)
	line("Lý do: %s", reasonLabels[dto.Reason])
	line("Trạng thái: %s", statusLabels[dto.Status])
	line("Người đề nghị: %s, ngày %s", dto.RequestedBy.FullName, care.InClinicTime(dto.RequestedAt).Format("02/01/2006"))
	if dto.DecidedBy != nil {
		line("Người duyệt: %s", dto.DecidedBy.FullName)
	}
	line("Tóm tắt: %s", dto.Summary)
	if dto.Reason == "patient_stopped" {
		signed := "chưa ký"
		if dto.IsCommitmentSigned {
			signed = "đã ký trên giấy"
		}
		line("Cam kết tự ngừng trái chỉ định: %s", signed)
	}
	for _, answer := range dto.Checklist {
		for _, item := range checklistItems {
			if item.Code != answer["item"] {
				continue
			}
			if missing := answer["missing_reason"]; missing != "" {
				line("- %s: còn thiếu (%s)", item.Label, missing)
			} else {
				line("- %s: đã làm", item.Label)
			}
		}
	}
	if dto.FollowUpOn != nil {
		line("Tái khám: %s", care.ParseDay(*dto.FollowUpOn).Format("02/01/2006"))
	}
	return &closureForm{
		ContentType: "text/plain; charset=utf-8", ContentDisposition: `attachment; filename="phieu-dong-dot.txt"`,
		CacheControl: "private, no-store", Body: []byte(b.String()),
	}, nil
}

var reasonLabels = map[string]string{
	"completed": "Hoàn thành", "transferred": "Chuyển tuyến", "patient_stopped": "Người bệnh xin dừng",
	"lost_contact": "Mất liên lạc", "doctor_stopped": "Bác sĩ ngừng điều trị", "out_of_scope": "Ngoài phạm vi điều trị",
	"condition_changed": "Thay đổi tình trạng, mở đợt mới", "deceased": "Người bệnh đã mất",
}

var statusLabels = map[string]string{
	"pending": "đang chờ", "approved": "đã duyệt, chờ đến hạn", "closed": "đã đóng", "withdrawn": "đã rút", "rejected": "không được duyệt",
}
