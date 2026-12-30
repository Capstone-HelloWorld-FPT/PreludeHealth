package complaints

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

const (
	acknowledgeWithinDays    = 3
	answerWorkingDaysSetting = "complaint_answer_working_days"
)

type SendInput struct {
	Body struct {
		ClientKey   uuid.UUID `json:"client_key" doc:"Chosen by the client; sending the same key again stores nothing twice"`
		Category    string    `json:"category" enum:"clinical,administrative"`
		IsAboutHead bool      `json:"is_about_head" doc:"It is about the Trưởng khoa, who then never sees it"`
		Content     string    `json:"content" maxLength:"4000"`

		WantedVia     string  `json:"wanted_via" enum:"app,phone,paper" doc:"How the sender wants the answer"`
		WantedContact *string `json:"wanted_contact,omitempty" maxLength:"300" nullable:"true" doc:"The number to call, or the address to write to; no address means they collect it"`
	}
}

type ReceiveInput struct {
	Body struct {
		ClientKey      uuid.UUID  `json:"client_key" doc:"Chosen by the client; sending the same key again stores nothing twice"`
		Channel        string     `json:"channel" enum:"counter,phone"`
		Category       string     `json:"category" enum:"clinical,administrative"`
		IsAboutHead    bool       `json:"is_about_head"`
		SenderName     string     `json:"sender_name" maxLength:"200"`
		SenderPhone    *string    `json:"sender_phone,omitempty" maxLength:"20" nullable:"true"`
		PatientID      *uuid.UUID `json:"patient_id,omitempty" doc:"The patient it is about"`
		Content        string     `json:"content" maxLength:"4000"`
		ReceivedOn     string     `json:"received_on" format:"date"`
		IsAcknowledged bool       `json:"is_acknowledged" doc:"The sender has been told that it arrived"`

		WantedVia     string  `json:"wanted_via" enum:"phone,paper" doc:"How the sender wants the answer"`
		WantedContact *string `json:"wanted_contact,omitempty" maxLength:"300" nullable:"true" doc:"The number to call, or the address to write to; no address means they collect it"`
	}
}

func (f *Feature) send(ctx context.Context, acc *ent.Account, in *SendInput) (*rest.Body[complaintBody], error) {
	content := strings.TrimSpace(in.Body.Content)
	if content == "" {
		return nil, errNoContent()
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "complaint.send", func(db *ent.Client) (uuid.UUID, error) {
		now := f.Now()
		create := db.Complaint.Create().SetChannel(complaint.ChannelApp).SetSenderName(care.AccountName(acc)).
			SetSenderAccountID(acc.ID).SetCreatedAt(now).SetAcknowledgedAt(now).SetAcknowledgedVia(complaint.AcknowledgedViaApp).
			SetStatus(complaint.StatusAcknowledged).SetCategory(complaint.Category(in.Body.Category)).
			SetIsAboutHead(in.Body.IsAboutHead).SetContent(content).SetCreatedBy(acc.ID)
		if err := setWish(create, in.Body.WantedVia, in.Body.WantedContact); err != nil {
			return uuid.Nil, err
		}
		filed, err := f.store(ctx, db, create, f.Today())
		if err != nil {
			return uuid.Nil, err
		}
		return filed.ID, f.Tell(ctx, db, care.Notice{
			Type: "complaint.received", Title: "Phòng khám đã nhận khiếu nại của bạn",
			Body: "Mở ứng dụng để xem hạn trả lời.",
		}, acc.ID)
	})
	if err != nil {
		return nil, err
	}
	return f.present(ctx, acc, id)
}

func (f *Feature) receive(ctx context.Context, acc *ent.Account, in *ReceiveInput) (*rest.Body[complaintBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ComplaintsReceive); err != nil {
		return nil, err
	}
	content := strings.TrimSpace(in.Body.Content)
	if content == "" {
		return nil, errNoContent()
	}
	senderName := strings.TrimSpace(in.Body.SenderName)
	if senderName == "" {
		return nil, rest.Invalid("sender_name", "Hãy nhập họ tên người gửi.")
	}
	receivedOn := care.ParseDay(in.Body.ReceivedOn)
	if receivedOn.After(f.Today()) {
		return nil, rest.Invalid("received_on", "Ngày nhận không được sau hôm nay.")
	}

	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "complaint.receive", func(db *ent.Client) (uuid.UUID, error) {
		now := f.Now()
		create := db.Complaint.Create().SetChannel(complaint.Channel(in.Body.Channel)).SetSenderName(senderName).SetCreatedAt(now).
			SetCategory(complaint.Category(in.Body.Category)).SetIsAboutHead(in.Body.IsAboutHead).
			SetContent(content).SetCreatedBy(acc.ID)
		if err := setWish(create, in.Body.WantedVia, in.Body.WantedContact); err != nil {
			return uuid.Nil, err
		}
		if phone := strings.TrimSpace(care.Or0(in.Body.SenderPhone)); phone != "" {
			create.SetSenderPhone(phone)
		}
		if in.Body.PatientID != nil {
			about, err := db.Patient.Get(ctx, *in.Body.PatientID)
			if err != nil {
				return uuid.Nil, err
			}
			create.SetPatientID(about.ID)
		}
		if in.Body.IsAcknowledged {
			create.SetStatus(complaint.StatusAcknowledged).SetAcknowledgedAt(now).SetAcknowledgedBy(acc.ID)
			if in.Body.Channel == string(complaint.ChannelPhone) {
				create.SetAcknowledgedVia(complaint.AcknowledgedViaPhone)
			}
		}
		filed, err := f.store(ctx, db, create, receivedOn)
		if err != nil {
			return uuid.Nil, err
		}
		return filed.ID, nil
	})
	if err != nil {
		return nil, err
	}
	return f.present(ctx, acc, id)
}

func (f *Feature) store(
	ctx context.Context, db *ent.Client, create *ent.ComplaintCreate, receivedOn time.Time,
) (*ent.Complaint, error) {
	answerWithinDays, err := settings.Number(ctx, db, answerWorkingDaysSetting)
	if err != nil {
		return nil, err
	}
	ackDueOn, err := f.AfterWorkingDays(ctx, db, care.LegalDeadline, receivedOn, acknowledgeWithinDays)
	if err != nil {
		return nil, err
	}
	answerDueOn, err := f.AfterWorkingDays(ctx, db, care.LegalDeadline, receivedOn, answerWithinDays)
	if err != nil {
		return nil, err
	}
	stored, err := create.SetReceivedOn(receivedOn).SetAckDueOn(ackDueOn).SetAnswerDueOn(answerDueOn).Save(ctx)
	if err != nil {
		return nil, err
	}

	filed, err := load(ctx, db, complaint.IDEQ(stored.ID))
	if err != nil {
		return nil, err
	}
	if err := f.record(ctx, db, audit.By(filed.CreatedBy, "complaint.received"), filed); err != nil {
		return nil, err
	}
	return filed, f.tellStaff(ctx, db, filed, care.Notice{
		Type: "complaint.assigned", Title: "Có khiếu nại mới", Body: "Mở ứng dụng để xem hạn và xử lý.",
	}, rbac.ComplaintsManage)
}

func errNoContent() error { return rest.Invalid("content", "Hãy nhập nội dung khiếu nại.") }
