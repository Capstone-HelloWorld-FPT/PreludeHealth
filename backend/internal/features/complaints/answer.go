package complaints

import (
	"context"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type ExtendInput struct {
	rest.ID
	Body struct {
		Reason   string `json:"reason" maxLength:"1000" doc:"The sender reads it"`
		NewDueOn string `json:"new_due_on" format:"date"`
		ToldVia  string `json:"told_via" enum:"app,phone,paper"`
	}
}

type AnswerInput struct {
	rest.ID
	Body struct {
		Answer  string `json:"answer,omitempty" maxLength:"4000" doc:"Left out only when a letter written elsewhere answers it"`
		ToldVia string `json:"told_via" enum:"app,phone,paper"`

		OtherViaReason string `json:"other_via_reason,omitempty" maxLength:"500" doc:"Needed when told_via is not what the sender asked for. The sender reads it"`
	}
}

func (f *Feature) extend(ctx context.Context, acc *ent.Account, in *ExtendInput) (*struct{}, error) {
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" {
		return nil, errNoReason()
	}
	newDueOn := care.ParseDay(in.Body.NewDueOn)
	return nil, f.change(ctx, acc, in.ID.ID, func(db *ent.Client, v viewer, filed *ent.Complaint) error {
		if !v.isResponder(filed) {
			return v.refusalFor(filed)
		}
		isRepeat := filed.ExtendedDueOn != nil && filed.ExtendedDueOn.Equal(newDueOn) &&
			care.Or0(filed.ExtensionReason) == reason
		if isRepeat {
			return nil
		}
		if filed.Status == complaint.StatusAnswered {
			return errAnswered()
		}
		if !newDueOn.After(currentDue(filed)) || newDueOn.Before(f.Today()) {
			return rest.Invalid("new_due_on", "Hạn trả lời mới phải sau hạn hiện tại và không ở quá khứ.")
		}
		if err := checkToldVia(ctx, db, filed, in.Body.ToldVia); err != nil {
			return err
		}
		update := db.Complaint.UpdateOne(filed).SetExtendedDueOn(newDueOn).SetExtensionReason(reason).
			SetExtensionToldVia(complaint.ExtensionToldVia(in.Body.ToldVia)).SetExtendedAt(f.Now()).
			SetAnswerRemindersSent(0)
		f.acknowledgeWith(update, filed, acc.ID, in.Body.ToldVia)
		if err := update.Exec(ctx); err != nil {
			return err
		}
		if err := f.record(ctx, db, audit.By(acc.ID, "complaint.extended"), filed); err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "complaint.extended", Title: "Phòng khám dời hạn trả lời khiếu nại của bạn",
			Body: "Mở ứng dụng để xem hạn trả lời mới và lý do.",
		}, care.Or0(filed.SenderAccountID))
	})
}

func (f *Feature) answer(ctx context.Context, acc *ent.Account, in *AnswerInput) (*struct{}, error) {
	written := strings.TrimSpace(in.Body.Answer)
	return nil, f.change(ctx, acc, in.ID.ID, func(db *ent.Client, v viewer, filed *ent.Complaint) error {
		isRepeat := care.Or0(filed.AnsweredBy) == acc.ID && care.Or0(filed.Answer) == written &&
			string(care.Or0(filed.AnsweredVia)) == in.Body.ToldVia
		if isRepeat {
			return nil
		}
		isLetterNeeded, err := f.isLetterNeeded(ctx, db, filed)
		if err != nil {
			return err
		}
		isByLetter := isLetterNeeded && written == "" && v.recordsLetters(filed)
		if !v.isResponder(filed) && !isByLetter {
			return v.refusalFor(filed)
		}
		if filed.Status == complaint.StatusAnswered {
			return errAnswered()
		}
		if isByLetter && in.Body.ToldVia != "paper" {
			return rest.Invalid("told_via", "Khiếu nại này được trả lời bằng văn bản.")
		}
		if !isByLetter && written == "" {
			return rest.Invalid("answer", "Hãy nhập câu trả lời.")
		}
		wanted := string(care.Or0(filed.WantedVia))
		isAnotherWay := !isByLetter && wanted != "" && wanted != in.Body.ToldVia
		reason := strings.TrimSpace(in.Body.OtherViaReason)
		if isAnotherWay && reason == "" {
			return rest.Invalid("other_via_reason", "Hãy ghi lý do trả lời khác cách người gửi chọn.")
		}
		if !isAnotherWay {
			reason = ""
		}
		return f.storeAnswer(ctx, db, filed, acc.ID, written, in.Body.ToldVia, reason)
	})
}

func (f *Feature) storeAnswer(
	ctx context.Context, db *ent.Client, filed *ent.Complaint, accountID int64, written, toldVia, otherViaReason string,
) error {
	if err := checkToldVia(ctx, db, filed, toldVia); err != nil {
		return err
	}
	update := db.Complaint.UpdateOne(filed).SetStatus(complaint.StatusAnswered).SetAnsweredAt(f.Now()).
		SetAnsweredBy(accountID).SetAnsweredVia(complaint.AnsweredVia(toldVia))
	if otherViaReason != "" {
		update.SetOtherViaReason(otherViaReason)
	}
	if filed.Status == complaint.StatusReceived {
		update.SetAcknowledgedAt(f.Now()).SetAcknowledgedBy(accountID).
			SetAcknowledgedVia(complaint.AcknowledgedVia(toldVia))
	}
	action, body := "complaint.answered_on_paper", "Phòng khám gửi câu trả lời cho bạn bằng văn bản."
	if written != "" {
		update.SetAnswer(written)
		action, body = "complaint.answered", "Mở ứng dụng để xem câu trả lời."
	}
	if err := update.Exec(ctx); err != nil {
		return err
	}
	if err := f.record(ctx, db, audit.By(accountID, action), filed); err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "complaint.answered", Title: "Phòng khám đã trả lời khiếu nại của bạn", Body: body,
	}, care.Or0(filed.SenderAccountID))
}
