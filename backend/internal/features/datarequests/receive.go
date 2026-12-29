package datarequests

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type RequestFields struct {
	ClientKey uuid.UUID  `json:"client_key" doc:"Chosen by the client; sending the same key again stores nothing twice"`
	Subject   string     `json:"subject" enum:"patient,account"`
	PatientID *uuid.UUID `json:"patient_id,omitempty" nullable:"true" doc:"Required when the subject is a patient"`
	Kind      string     `json:"kind" enum:"access,correct,provide,restrict,object,erase"`
	About     string     `json:"about" enum:"administrative,clinical,account,files"`
	Details   string     `json:"details" maxLength:"4000"`
}

type SendInput struct {
	Body RequestFields
}

type ReceiveInput struct {
	Body struct {
		RequestFields
		RequesterKind     string     `json:"requester_kind" enum:"patient,representative,account_owner"`
		RepresentativeID  *uuid.UUID `json:"representative_id,omitempty" nullable:"true"`
		AccountEmail      *string    `json:"account_email,omitempty" nullable:"true" maxLength:"255" doc:"The account that can't sign in any more"`
		ReceivedOn        string     `json:"received_on" format:"date"`
		IsIdentityChecked bool       `json:"is_identity_checked"`
	}
}

func (body *RequestFields) check() error {
	body.Details = strings.TrimSpace(body.Details)
	if body.Details == "" {
		return rest.Invalid("details", "Hãy nhập nội dung yêu cầu.")
	}
	isAccount := body.Subject == string(datarequest.SubjectAccount)
	if isAccount == (body.PatientID != nil) {
		return rest.Invalid("patient_id", "Chỉ chọn người bệnh khi yêu cầu về dữ liệu của người bệnh.")
	}
	if !fits(datarequest.Subject(body.Subject), datarequest.About(body.About)) {
		return errWrongPart()
	}
	return nil
}

func fits(subject datarequest.Subject, about datarequest.About) bool {
	switch about {
	case datarequest.AboutAccount:
		return subject == datarequest.SubjectAccount
	case datarequest.AboutFiles:
		return true
	default:
		return subject == datarequest.SubjectPatient
	}
}

func errWrongPart() error {
	return rest.Invalid("about", "Phần dữ liệu này không thuộc đối tượng đã chọn.")
}

func (f *Feature) send(ctx context.Context, acc *ent.Account, in *SendInput) (*rest.Body[dataRequestBody], error) {
	if err := in.Body.check(); err != nil {
		return nil, err
	}
	var person *ent.Patient
	if in.Body.PatientID != nil {
		var err error
		person, err = f.DB.Patient.Get(ctx, *in.Body.PatientID)
		if ent.IsNotFound(err) {
			return nil, errNotEntitled
		}
		if err != nil {
			return nil, err
		}
	}

	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "data_request.send", func(db *ent.Client) (uuid.UUID, error) {
		who := asAccountOwner(acc)
		if person != nil {
			var err error
			if who, err = f.requesterOf(ctx, db, acc, person); err != nil {
				return uuid.Nil, err
			}
		}
		create := draft(db, &in.Body, who).SetChannel(datarequest.ChannelApp).SetCreatedBy(acc.ID)
		return f.store(ctx, db, create, &in.Body, f.Today())
	})
	if err != nil {
		return nil, f.logRefusal(ctx, acc, person, err)
	}
	return f.present(ctx, acc, id)
}

func (f *Feature) receive(ctx context.Context, acc *ent.Account, in *ReceiveInput) (*rest.Body[dataRequestBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.DataRequestsReceive); err != nil {
		return nil, err
	}
	body := &in.Body
	if err := body.check(); err != nil {
		return nil, err
	}
	isAccount := body.Subject == string(datarequest.SubjectAccount)
	if isAccount != (body.RequesterKind == string(datarequest.RequesterKindAccountOwner)) {
		return nil, rest.Invalid("requester_kind", "Người yêu cầu không phù hợp với đối tượng đã chọn.")
	}
	if !body.IsIdentityChecked {
		return nil, rest.Invalid("is_identity_checked", "Hãy kiểm tra giấy tờ của người yêu cầu trước khi nhận.")
	}
	receivedOn := care.ParseDay(body.ReceivedOn)
	if receivedOn.After(f.Today()) {
		return nil, rest.Invalid("received_on", "Ngày nhận không được sau hôm nay.")
	}

	var person *ent.Patient
	if body.PatientID != nil {
		var err error
		if person, err = f.DB.Patient.Get(ctx, *body.PatientID); err != nil {
			return nil, err
		}
		desk := care.Party{Relation: care.Staff, Permission: rbac.DataRequestsReceive}
		if _, err := f.Require(ctx, acc, person, "patient", person.ID, desk); err != nil {
			return nil, err
		}
	}

	id, err := f.Once(ctx, acc.ID, body.ClientKey, "data_request.receive", func(db *ent.Client) (uuid.UUID, error) {
		who, err := f.atTheCounter(ctx, db, person, in)
		if err != nil {
			return uuid.Nil, err
		}
		if care.Or0(who.accountID) == acc.ID {
			return uuid.Nil, rbac.ErrForbidden
		}
		create := draft(db, &body.RequestFields, who).SetChannel(datarequest.ChannelCounter).
			SetIsIdentityChecked(true).SetCreatedBy(acc.ID)
		return f.store(ctx, db, create, &body.RequestFields, receivedOn)
	})
	if err != nil {
		return nil, f.logRefusal(ctx, acc, person, err)
	}
	return f.present(ctx, acc, id)
}

func (f *Feature) atTheCounter(
	ctx context.Context, db *ent.Client, person *ent.Patient, in *ReceiveInput,
) (requester, error) {
	if person != nil {
		return f.counterRequester(ctx, db, person, in.Body.RequesterKind, in.Body.RepresentativeID)
	}
	owner, err := lockedOutOwner(ctx, db, strings.TrimSpace(care.Or0(in.Body.AccountEmail)))
	if err != nil {
		return requester{}, err
	}
	return asAccountOwner(owner), nil
}

func draft(db *ent.Client, body *RequestFields, who requester) *ent.DataRequestCreate {
	create := db.DataRequest.Create().SetSubject(datarequest.Subject(body.Subject)).
		SetKind(datarequest.Kind(body.Kind)).SetAbout(datarequest.About(body.About)).SetDetails(body.Details).
		SetRequesterKind(who.kind).SetRequesterName(who.name).SetNillableRequesterAccountID(who.accountID).
		SetNillableRepresentativeID(who.representativeID)
	if body.PatientID != nil {
		return create.SetPatientID(*body.PatientID)
	}
	return create.SetAccountID(*who.accountID)
}

func defaultHandler(about datarequest.About) datarequest.Handler {
	switch about {
	case datarequest.AboutClinical:
		return datarequest.HandlerMainDoctor
	case datarequest.AboutAccount, datarequest.AboutFiles:
		return datarequest.HandlerAdmin
	default:
		return datarequest.HandlerReception
	}
}

func (f *Feature) store(
	ctx context.Context, db *ent.Client, create *ent.DataRequestCreate, body *RequestFields, receivedOn time.Time,
) (uuid.UUID, error) {
	acknowledgeBy, err := ackDueOn(ctx, f.Clinic, db, receivedOn)
	if err != nil {
		return uuid.Nil, err
	}
	dueOn, err := answerDueOn(ctx, f.Clinic, db, datarequest.Kind(body.Kind), receivedOn, false)
	if err != nil {
		return uuid.Nil, err
	}
	stored, err := create.SetReceivedOn(receivedOn).SetAckDueOn(acknowledgeBy).SetDueOn(dueOn).
		SetHandler(defaultHandler(datarequest.About(body.About))).SetCreatedAt(f.Now()).Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}

	filed, err := load(ctx, db, datarequest.IDEQ(stored.ID))
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.record(ctx, db, audit.By(filed.CreatedBy, "data_request.received"), filed); err != nil {
		return uuid.Nil, err
	}
	err = f.tellStaff(ctx, db, filed, care.Notice{
		Type: "data_request.assigned", Title: "Có yêu cầu mới về dữ liệu", Body: "Mở ứng dụng để xem hạn và xử lý.",
	})
	if err != nil {
		return uuid.Nil, err
	}
	return filed.ID, f.Tell(ctx, db, care.Notice{
		Type: "data_request.received", Title: "Phòng khám đã nhận yêu cầu về dữ liệu của bạn",
		Body: "Mở ứng dụng để xem hạn trả lời.",
	}, care.Or0(filed.RequesterAccountID))
}

func (f *Feature) logRefusal(ctx context.Context, acc *ent.Account, person *ent.Patient, err error) error {
	isRefusal := errors.Is(err, errNotEntitled) || errors.Is(err, rbac.ErrForbidden)
	if person == nil || !isRefusal {
		return err
	}
	if logged := f.Refuse(ctx, acc, person, "patient", person.ID); !errors.Is(logged, rbac.ErrForbidden) {
		return logged
	}
	return err
}
