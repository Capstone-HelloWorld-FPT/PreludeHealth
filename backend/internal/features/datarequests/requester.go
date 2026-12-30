package datarequests

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

var errNotEntitled = rest.Refuse(
	"not_entitled", "Chỉ người bệnh hoặc người đại diện theo pháp luật được yêu cầu về dữ liệu này.")

type requester struct {
	kind             datarequest.RequesterKind
	name             string
	accountID        *int64
	representativeID *uuid.UUID
}

func patientMayAsk(maker care.DecisionMaker) bool {
	return maker.Kind == care.PatientDecides || maker.IsCapacityPending
}

func representativeMayAsk(named *ent.Representative, maker care.DecisionMaker) bool {
	isDeciding := maker.Kind == care.RepresentativeDecides && maker.RepresentativeID == named.ID
	return isDeciding && maker.MayConsentToData
}

func asPatient(person *ent.Patient) requester {
	return requester{kind: datarequest.RequesterKindPatient, name: care.PatientName(person), accountID: person.AccountID}
}

func asRepresentative(named *ent.Representative) requester {
	return requester{
		kind: datarequest.RequesterKindRepresentative, name: named.FullName, accountID: named.AccountID,
		representativeID: &named.ID,
	}
}

func asAccountOwner(owner *ent.Account) requester {
	return requester{kind: datarequest.RequesterKindAccountOwner, name: care.AccountName(owner), accountID: &owner.ID}
}

func (f *Feature) requesterOf(
	ctx context.Context, db *ent.Client, acc *ent.Account, person *ent.Patient,
) (requester, error) {
	maker, err := f.DecisionMakers.For(ctx, db, person.ID)
	if err != nil {
		return requester{}, err
	}
	if care.Or0(person.AccountID) == acc.ID {
		if !patientMayAsk(maker) {
			return requester{}, errNotEntitled
		}
		return asPatient(person), nil
	}
	named, err := db.Representative.Query().Where(
		representative.PatientIDEQ(person.ID), representative.AccountIDEQ(acc.ID), representative.EndedAtIsNil(),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return requester{}, errNotEntitled
	}
	if err != nil {
		return requester{}, err
	}
	if !representativeMayAsk(named, maker) {
		return requester{}, errNotEntitled
	}
	return asRepresentative(named), nil
}

func (f *Feature) counterRequester(
	ctx context.Context, db *ent.Client, person *ent.Patient, kind string, representativeID *uuid.UUID,
) (requester, error) {
	maker, err := f.DecisionMakers.For(ctx, db, person.ID)
	if err != nil {
		return requester{}, err
	}
	if kind == string(datarequest.RequesterKindPatient) {
		if !patientMayAsk(maker) {
			return requester{}, errNotEntitled
		}
		return asPatient(person), nil
	}
	named, err := db.Representative.Query().Where(
		representative.IDEQ(care.Or0(representativeID)), representative.PatientIDEQ(person.ID),
		representative.EndedAtIsNil(),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return requester{}, rest.Invalid("representative_id", "Hãy chọn người đại diện đang còn hiệu lực.")
	}
	if err != nil {
		return requester{}, err
	}
	if !representativeMayAsk(named, maker) {
		return requester{}, errNotEntitled
	}
	return asRepresentative(named), nil
}

func lockedOutOwner(ctx context.Context, db *ent.Client, email string) (*ent.Account, error) {
	owner, err := db.Account.Query().Where(account.EmailEqualFold(email)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, rest.Invalid("account_email", "Không tìm thấy tài khoản với email này.")
	}
	if err != nil {
		return nil, err
	}
	if owner.Status == account.StatusActive {
		return nil, rest.Invalid("account_email", "Tài khoản này còn đăng nhập được, chủ tài khoản tự gửi trong ứng dụng.")
	}
	return owner, nil
}
