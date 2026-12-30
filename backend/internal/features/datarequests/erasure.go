package datarequests

import (
	"context"
	"encoding/json"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/features/profile"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

const eraseAvatar = "avatar"

type KeptPartDTO struct {
	Code   string `json:"code" enum:"medical_record,consent_evidence,access_log,login_log"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Basis  string `json:"basis"`
}

var (
	keptMedicalRecord = KeptPartDTO{
		Code: "medical_record", Name: "Bệnh án",
		Reason: "Phải lưu 10 năm, người bệnh đã mất thì 30 năm.",
		Basis:  "Thông tư 33/2025/TT-BYT về thời hạn lưu trữ hồ sơ, và Luật Bảo vệ dữ liệu cá nhân 91/2025/QH15, Điều 14.",
	}
	keptConsentEvidence = KeptPartDTO{
		Code: "consent_evidence", Name: "Bằng chứng đồng ý",
		Reason: "Phòng khám phải chứng minh được việc đã đồng ý, nên lưu cùng thời hạn với bệnh án.",
		Basis:  "Luật Bảo vệ dữ liệu cá nhân 91/2025/QH15 và Nghị định 356/2025/NĐ-CP.",
	}
	keptAccessLog = KeptPartDTO{
		Code: "access_log", Name: "Nhật ký xem bệnh án",
		Reason: "Cho biết ai đã xem dữ liệu, nên lưu cùng thời hạn với bệnh án.",
		Basis:  "Luật Bảo vệ dữ liệu cá nhân 91/2025/QH15 và Nghị định 356/2025/NĐ-CP.",
	}
	keptLoginLog = KeptPartDTO{
		Code: "login_log", Name: "Nhật ký đăng nhập",
		Reason: "Để điều tra khi tài khoản bị xâm nhập, lưu ít nhất 12 tháng.",
		Basis:  "Nghị định 333/2026/NĐ-CP.",
	}
)

func keptParts(subject datarequest.Subject, isPatientAccount bool) []KeptPartDTO {
	if subject == datarequest.SubjectPatient {
		return []KeptPartDTO{keptMedicalRecord, keptConsentEvidence, keptAccessLog}
	}
	if isPatientAccount {
		return []KeptPartDTO{keptLoginLog, keptConsentEvidence}
	}
	return []KeptPartDTO{keptLoginLog}
}

func subjectAccountID(filed *ent.DataRequest) int64 {
	if filed.Edges.Patient != nil {
		return care.Or0(filed.Edges.Patient.AccountID)
	}
	return care.Or0(filed.AccountID)
}

func isPatientAccount(ctx context.Context, db *ent.Client, accountID int64) (bool, error) {
	isPatient, err := db.Patient.Query().Where(patient.AccountIDEQ(accountID)).Exist(ctx)
	if err != nil || isPatient {
		return isPatient, err
	}
	return db.Representative.Query().Where(representative.AccountIDEQ(accountID)).Exist(ctx)
}

func hasAvatar(ctx context.Context, db *ent.Client, accountID int64) (bool, error) {
	return db.Account.Query().Where(account.IDEQ(accountID), account.AvatarPathNEQ("")).Exist(ctx)
}

func (f *Feature) describeErasure(
	ctx context.Context, v viewer, filed *ent.DataRequest, doctors mainDoctors, details *DataRequestDetailsDTO,
) error {
	if filed.Kind != datarequest.KindErase {
		return nil
	}
	if filed.Status == datarequest.StatusAnswered {
		details.Erased = append(details.Erased, filed.Erased...)
		return json.Unmarshal(filed.Kept, &details.Kept)
	}
	accountID := subjectAccountID(filed)
	isLinked, err := isPatientAccount(ctx, f.DB, accountID)
	if err != nil {
		return err
	}
	details.Kept = keptParts(filed.Subject, isLinked)
	if !v.handles(filed, doctors) || !v.mayManage {
		return nil
	}
	has, err := hasAvatar(ctx, f.DB, accountID)
	if has {
		details.Erasable = []string{eraseAvatar}
	}
	return err
}

func erase(ctx context.Context, db *ent.Client, filed *ent.DataRequest, actorID int64) (string, error) {
	errNoAvatar := rest.Invalid("erase", "Không có ảnh đại diện để xóa.")
	accountID := subjectAccountID(filed)
	if accountID == 0 {
		return "", errNoAvatar
	}
	key, err := profile.ClearAvatar(ctx, db, actorID, accountID)
	if err == nil && key == "" {
		return "", errNoAvatar
	}
	return key, err
}
