package caregivers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/caregiverlink"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// codeLasts is how long a code may be used.
const codeLasts = 48 * time.Hour

func hashOf(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

type linkInvitationBody struct {
	Code      string    `json:"code" doc:"Shown only now. Give it to the relative"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (f *Feature) invite(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[linkInvitationBody], error) {
	person, err := f.controlled(ctx, acc)
	if err != nil {
		return nil, err
	}
	if err := f.requireSharing(ctx, person.ID); err != nil {
		return nil, err
	}
	code := rand.Text()[:10]
	expires := f.Now().Add(codeLasts)
	err = f.InTx(ctx, func(db *ent.Client) error {
		invitation, err := db.CaregiverLink.Create().SetPatientID(person.ID).SetCodeHash(hashOf(code)).SetCodeExpiresAt(expires).
			SetGroups([]string{}).SetCreatedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
		if err != nil {
			return err
		}
		return f.record(ctx, db, acc, "caregiver.invited", invitation, map[string]any{})
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(linkInvitationBody{Code: code, ExpiresAt: expires})
}

type RedeemInput struct {
	Body struct {
		Code string `json:"code" minLength:"1" maxLength:"40"`
	}
}

type redeemedBody struct {
	Status string `json:"status" enum:"pending" doc:"Nothing opens until the patient approves"`
}

// redeem answers the same for a wrong, used and expired code, so nobody learns which codes exist.
func (f *Feature) redeem(ctx context.Context, acc *ent.Account, in *RedeemInput) (*rest.Body[redeemedBody], error) {
	err := f.InTx(ctx, func(db *ent.Client) error {
		invitation, err := db.CaregiverLink.Query().Where(
			caregiverlink.CodeHashEQ(hashOf(in.Body.Code)), caregiverlink.StatusEQ(caregiverlink.StatusInvited),
			caregiverlink.CodeExpiresAtGT(f.Now()),
		).WithPatient().ForUpdate().Only(ctx)
		if ent.IsNotFound(err) {
			return rest.Refuse("code_unusable", "Mã không đúng, đã dùng hoặc đã hết hạn. Hãy xin mã mới.")
		}
		if err != nil {
			return err
		}
		person := invitation.Edges.Patient
		if care.Or0(person.AccountID) == acc.ID {
			return rest.Refuse("code_unusable", "Bạn không thể liên kết với chính hồ sơ của mình.")
		}
		isLinked, err := db.CaregiverLink.Query().Where(
			caregiverlink.PatientIDEQ(person.ID), caregiverlink.CaregiverIDEQ(acc.ID),
			caregiverlink.StatusIn(caregiverlink.StatusPending, caregiverlink.StatusActive),
		).Exist(ctx)
		if err != nil {
			return err
		}
		if isLinked {
			return rest.Refuse("already_linked", "Bạn đã liên kết hoặc đang chờ duyệt với người bệnh này.")
		}
		if err := invitation.Update().SetCaregiverID(acc.ID).SetStatus(caregiverlink.StatusPending).Exec(ctx); err != nil {
			return err
		}
		if err := f.record(ctx, db, acc, "caregiver.requested", invitation, map[string]any{}); err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "caregiver.requested", Title: "Có người xin liên kết", Body: "Mở ứng dụng để duyệt hoặc từ chối.",
		}, invitation.CreatedBy)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(redeemedBody{Status: "pending"})
}
