package datarequests

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/features/profile"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ExtendInput struct {
	rest.ID
	Body struct {
		NewDueOn string `json:"new_due_on" format:"date"`
		Reason   string `json:"reason" maxLength:"1000" doc:"The requester reads it"`
		ToldVia  string `json:"told_via" enum:"app,phone,paper"`
	}
}

type AnswerInput struct {
	rest.ID
	Body struct {
		Outcome string   `json:"outcome" enum:"done,partly_done,refused"`
		Answer  string   `json:"answer" maxLength:"4000"`
		ToldVia string   `json:"told_via" enum:"app,phone,paper"`
		Erase   []string `json:"erase,omitempty" enum:"avatar" maxItems:"1" doc:"Needs data_requests.manage"`
	}
}

func (f *Feature) extend(ctx context.Context, acc *ent.Account, in *ExtendInput) (*struct{}, error) {
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" {
		return nil, rest.Invalid("reason", "Hãy nhập lý do.")
	}
	newDueOn := care.ParseDay(in.Body.NewDueOn)
	return nil, f.change(ctx, acc, in.ID.ID, func(s step) error {
		filed := s.filed
		if !s.viewer.handles(filed, s.doctors) {
			return rbac.ErrForbidden
		}
		isExtended := filed.ExtendedDueOn != nil
		if isExtended && filed.ExtendedDueOn.Equal(newDueOn) && care.Or0(filed.ExtensionReason) == reason {
			return nil
		}
		if filed.Status == datarequest.StatusAnswered {
			return errAnswered()
		}
		if isExtended {
			return rest.Refuse("already_extended", "Mỗi yêu cầu chỉ được gia hạn một lần.")
		}
		if f.IsOverdue(filed.DueOn) {
			return rest.Refuse("overdue", "Đã quá hạn nên không gia hạn được. Hãy trả lời ngay.")
		}
		latest, err := latestExtensionOn(ctx, f.Clinic, s.db, filed.Kind, filed.DueOn)
		if err != nil {
			return err
		}
		if !newDueOn.After(filed.DueOn) {
			return rest.Invalid("new_due_on", "Ngày mới phải sau hạn hiện tại.")
		}
		if newDueOn.After(latest) {
			return rest.Invalid("new_due_on", "Ngày mới vượt quá thời gian được gia hạn.")
		}
		if err := checkToldVia(ctx, s.db, filed, in.Body.ToldVia); err != nil {
			return err
		}

		err = s.db.DataRequest.UpdateOne(filed).SetExtendedDueOn(newDueOn).SetExtensionReason(reason).
			SetExtensionToldVia(datarequest.ExtensionToldVia(in.Body.ToldVia)).SetExtendedAt(f.Now()).
			SetAnswerRemindersSent(0).Exec(ctx)
		if err != nil {
			return err
		}
		entry := audit.By(acc.ID, "data_request.extended").Changed("extended_due_on", "extension_reason")
		if err := f.record(ctx, s.db, entry, filed); err != nil {
			return err
		}
		return f.Tell(ctx, s.db, care.Notice{
			Type: "data_request.extended", Title: "Yêu cầu về dữ liệu của bạn cần thêm thời gian",
			Body: "Mở ứng dụng để xem ngày mới và lý do.",
		}, care.Or0(filed.RequesterAccountID))
	})
}

func checkAnswer(filed *ent.DataRequest, in *AnswerInput) error {
	isErasure := filed.Kind == datarequest.KindErase
	outcome := datarequest.Outcome(in.Body.Outcome)
	switch {
	case in.Body.Answer == "":
		return rest.Invalid("answer", "Hãy nhập câu trả lời.")
	case !isErasure && len(in.Body.Erase) > 0:
		return rest.Invalid("erase", "Chỉ yêu cầu xóa mới chọn phần để xóa.")
	case isErasure && outcome == datarequest.OutcomeDone:
		return rest.Invalid("outcome", "Yêu cầu xóa có phần phải giữ lại, hãy chọn Làm một phần hoặc Từ chối.")
	case outcome == datarequest.OutcomeRefused && len(in.Body.Erase) > 0:
		return rest.Invalid("erase", "Đã từ chối thì không xóa gì.")
	}
	return nil
}

func (f *Feature) answer(ctx context.Context, acc *ent.Account, in *AnswerInput) (*struct{}, error) {
	in.Body.Answer = strings.TrimSpace(in.Body.Answer)
	erasedKey := ""
	err := f.change(ctx, acc, in.ID.ID, func(s step) error {
		filed := s.filed
		isRepeat := care.Or0(filed.AnsweredBy) == acc.ID && care.Or0(filed.Answer) == in.Body.Answer &&
			string(care.Or0(filed.Outcome)) == in.Body.Outcome &&
			string(care.Or0(filed.AnsweredVia)) == in.Body.ToldVia && slices.Equal(filed.Erased, in.Body.Erase)
		if isRepeat {
			return nil
		}
		isErasing := len(in.Body.Erase) > 0
		if !s.viewer.handles(filed, s.doctors) || (isErasing && !s.viewer.mayManage) {
			return rbac.ErrForbidden
		}
		if filed.Status == datarequest.StatusAnswered {
			return errAnswered()
		}
		if err := checkAnswer(filed, in); err != nil {
			return err
		}
		if err := checkToldVia(ctx, s.db, filed, in.Body.ToldVia); err != nil {
			return err
		}
		if slices.Contains(in.Body.Erase, eraseAvatar) {
			var err error
			if erasedKey, err = erase(ctx, s.db, filed, acc.ID); err != nil {
				return err
			}
		}
		return f.storeAnswer(ctx, s, acc.ID, in)
	})
	if err != nil {
		return nil, err
	}
	profile.DeleteAvatarFile(ctx, f.Avatars, erasedKey)
	return nil, nil
}

func (f *Feature) storeAnswer(ctx context.Context, s step, accountID int64, in *AnswerInput) error {
	filed, toldVia := s.filed, in.Body.ToldVia
	update := s.db.DataRequest.UpdateOne(filed).SetStatus(datarequest.StatusAnswered).
		SetOutcome(datarequest.Outcome(in.Body.Outcome)).SetAnswer(in.Body.Answer).SetAnsweredAt(f.Now()).
		SetAnsweredBy(accountID).SetAnsweredVia(datarequest.AnsweredVia(toldVia))
	if filed.Status == datarequest.StatusReceived {
		update.SetAcknowledgedAt(f.Now()).SetAcknowledgedBy(accountID).
			SetAcknowledgedVia(datarequest.AcknowledgedVia(toldVia))
	}
	if filed.Kind == datarequest.KindErase {
		isLinked, err := isPatientAccount(ctx, s.db, subjectAccountID(filed))
		if err != nil {
			return err
		}
		kept, err := json.Marshal(keptParts(filed.Subject, isLinked))
		if err != nil {
			return err
		}
		update.SetKept(kept).SetErased(in.Body.Erase)
	}
	if err := update.Exec(ctx); err != nil {
		return err
	}
	entry := audit.By(accountID, "data_request.answered").Changed("outcome", "answer")
	if err := f.record(ctx, s.db, entry, filed); err != nil {
		return err
	}
	return f.Tell(ctx, s.db, care.Notice{
		Type: "data_request.answered", Title: "Phòng khám đã trả lời yêu cầu về dữ liệu của bạn",
		Body: "Mở ứng dụng để xem câu trả lời.",
	}, care.Or0(filed.RequesterAccountID))
}
