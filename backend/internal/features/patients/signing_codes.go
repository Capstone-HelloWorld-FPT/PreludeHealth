package patients

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/verificationcode"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/rest"
)

const (
	maxSigningAttempts  = 3
	signingCodeInterval = time.Minute
)

var decisionLabels = map[string]string{
	"agreed": "ĐỒNG Ý điều trị", "refused": "TỪ CHỐI điều trị", "withdrawn": "RÚT LẠI đồng ý điều trị",
}

func signingPurpose(signing care.Signing) string {
	return "sign." + signing.Decision + ":" + signing.RoadmapVersionID.String()
}

// SendSigningCode emails last, so a failed email rolls the code back with the caller's transaction.
func (c Consents) SendSigningCode(ctx context.Context, db *ent.Client, patientID uuid.UUID, signing care.Signing) error {
	signer, err := c.signer(ctx, db, patientID)
	if err != nil {
		return err
	}
	if signer == nil {
		return rest.Refuse("signer_has_no_email", "Người ký chưa có tài khoản với email đã xác minh. Hãy dùng giấy đã ký.")
	}
	now := c.Clock()
	isTheirs := []predicate.VerificationCode{
		verificationcode.AccountIDEQ(signer.ID), verificationcode.PurposeHasPrefix("sign."),
	}
	wasJustSent, err := db.VerificationCode.Query().
		Where(append(isTheirs, verificationcode.CreatedAtGT(now.Add(-signingCodeInterval)))...).Exist(ctx)
	if err != nil {
		return err
	}
	if wasJustSent {
		return rest.Refuse("code_just_sent", "Vừa gửi mã cho người ký. Hãy chờ một phút rồi gửi lại.")
	}
	// Only the newest code works.
	err = db.VerificationCode.Update().Where(append(isTheirs, verificationcode.ConsumedAtIsNil())...).SetConsumedAt(now).Exec(ctx)
	if err != nil {
		return err
	}
	code, hash, err := authn.GenerateOTP()
	if err != nil {
		return err
	}
	err = db.VerificationCode.Create().SetAccountID(signer.ID).SetPurpose(signingPurpose(signing)).SetCodeHash(hash).
		SetCreatedAt(now).SetExpiresAt(now.Add(c.CodeTTL)).Exec(ctx)
	if err != nil {
		return err
	}
	err = c.Mailer.Send(ctx, mailer.Message{
		To: signer.Email, Subject: "Mã ký xác nhận của phòng khám",
		Text: fmt.Sprintf("Mã ký của bạn là %s. Mã có hiệu lực trong %d phút.\n\n"+
			"Đọc mã này cho nhân viên phòng khám nghĩa là bạn ký: %s. Nếu không muốn vậy, đừng đưa mã cho ai.",
			code, int(c.CodeTTL.Minutes()), decisionLabels[signing.Decision]),
	})
	if err != nil {
		slog.ErrorContext(ctx, "signing code email failed", "account_id", signer.ID, "err", err)
		return huma.Error502BadGateway("Không gửi được email chứa mã. Hãy thử lại hoặc dùng giấy đã ký.")
	}
	return nil
}

func (c Consents) UseSigningCode(
	ctx context.Context, db *ent.Client, patientID uuid.UUID, signing care.Signing, code string,
) (bool, error) {
	signer, err := c.signer(ctx, db, patientID)
	if err != nil || signer == nil {
		return false, err
	}
	now := c.Clock()
	sent, err := db.VerificationCode.Query().Where(
		verificationcode.AccountIDEQ(signer.ID), verificationcode.PurposeEQ(signingPurpose(signing)),
		verificationcode.ConsumedAtIsNil(), verificationcode.ExpiresAtGT(now),
	).Order(ent.Desc(verificationcode.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Counted before the code is compared, so guesses sent at the same moment can't get past the limit.
	counted, err := c.DB.VerificationCode.Update().
		Where(verificationcode.IDEQ(sent.ID), verificationcode.AttemptsLT(maxSigningAttempts)).AddAttempts(1).Save(ctx)
	if err != nil || counted == 0 || sent.CodeHash != authn.HashToken(strings.TrimSpace(code)) {
		return false, err
	}
	used, err := db.VerificationCode.Update().
		Where(verificationcode.IDEQ(sent.ID), verificationcode.ConsumedAtIsNil()).SetConsumedAt(now).Save(ctx)
	return used == 1, err
}

// signer is the account of whoever decides for the patient, or nil when no code can reach them.
func (c Consents) signer(ctx context.Context, db *ent.Client, patientID uuid.UUID) (*ent.Account, error) {
	maker, err := DecisionMakers{Clock: c.Clock}.For(ctx, db, patientID)
	if err != nil {
		return nil, err
	}
	var accountID *int64
	switch maker.Kind {
	case care.PatientDecides:
		person, err := db.Patient.Get(ctx, patientID)
		if err != nil {
			return nil, err
		}
		accountID = person.AccountID
	case care.RepresentativeDecides:
		person, err := db.Representative.Get(ctx, maker.RepresentativeID)
		if err != nil {
			return nil, err
		}
		accountID = person.AccountID
	}
	if accountID == nil {
		return nil, nil
	}
	signer, err := db.Account.Query().Where(account.IDEQ(*accountID), account.EmailVerifiedAtNotNil()).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return signer, err
}
