// Package delegations lets a doctor stand in for a department head who is away. platform/rbac gives the stand-in the
// permissions while a delegation runs.
package delegations

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/headdelegation"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

// minMonthsPractising is what the law asks of whoever answers for the clinic's treatment.
const minMonthsPractising = 36

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Head delegations"
	rest.Add(grp, tag, "head-delegations-list", http.MethodGet, "/head-delegations", "List who stands in for a department head", 200, f.list)
	rest.Add(grp, tag, "head-delegations-options", http.MethodGet, "/head-delegations/options", "List the roles this account may lend and the doctors who may stand in", 200, f.options)
	rest.Add(grp, tag, "head-delegations-create", http.MethodPost, "/head-delegations", "Let a doctor stand in for a department head", 201, f.create)
	rest.Add(grp, tag, "head-delegations-revoke", http.MethodDelete, "/head-delegations/{id}", "End a delegation now", 204, f.revoke)
}

type RoleRef struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

type DelegationDTO struct {
	ID          uuid.UUID       `json:"id"`
	From        care.AccountRef `json:"from"`
	To          care.AccountRef `json:"to"`
	Role        RoleRef         `json:"role"`
	StartsOn    string          `json:"starts_on" format:"date"`
	EndsOn      string          `json:"ends_on" format:"date" doc:"The last day, included"`
	HasApproval bool            `json:"has_approval"`
	RevokedAt   *time.Time      `json:"revoked_at"`
	CreatedAt   time.Time       `json:"created_at"`
}

type delegationsBody struct {
	Delegations []DelegationDTO `json:"delegations" doc:"Newest first, ended ones included"`
}

type delegationBody struct {
	Delegation DelegationDTO `json:"delegation"`
}

func withNames(q *ent.HeadDelegationQuery) *ent.HeadDelegationQuery {
	return q.WithFromAccount().WithToAccount().WithRole()
}

func toDTO(d *ent.HeadDelegation) DelegationDTO {
	return DelegationDTO{
		ID: d.ID, From: care.ToAccountRef(d.Edges.FromAccount), To: care.ToAccountRef(d.Edges.ToAccount),
		Role:     RoleRef{d.RoleID, d.Edges.Role.Label},
		StartsOn: care.DateOf(d.StartsAt).Format(time.DateOnly), EndsOn: lastDay(d.EndsAt).Format(time.DateOnly),
		HasApproval: d.ApprovalFileID != nil, RevokedAt: d.RevokedAt, CreatedAt: d.CreatedAt,
	}
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[delegationsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.HeadDelegationsManage); err != nil {
		return nil, err
	}
	rows, err := withNames(f.DB.HeadDelegation.Query()).Order(ent.Desc(headdelegation.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DelegationDTO, len(rows))
	for i, d := range rows {
		out[i] = toDTO(d)
	}
	return rest.OK(delegationsBody{out})
}

type CreateInput struct {
	Body struct {
		FromAccountID  int64      `json:"from_account_id" doc:"The department head who is away"`
		ToAccountID    int64      `json:"to_account_id" doc:"The doctor who stands in"`
		RoleID         int64      `json:"role_id" doc:"The role to lend, which the head must hold directly"`
		StartsOn       string     `json:"starts_on" format:"date"`
		EndsOn         string     `json:"ends_on" format:"date" doc:"The last day, included"`
		DocumentFileID uuid.UUID  `json:"document_file_id" doc:"The signed document, from POST /head-delegation-files"`
		ApprovalFileID *uuid.UUID `json:"approval_file_id,omitempty" nullable:"true" doc:"The authority's approval, for an absence of 90 days or more"`
	}
}

func (f *Feature) create(ctx context.Context, acc *ent.Account, in *CreateInput) (*rest.Body[delegationBody], error) {
	body := in.Body
	if err := f.requireMayLend(ctx, acc, body.RoleID); err != nil {
		return nil, err
	}
	first, last := care.ParseDay(body.StartsOn), care.ParseDay(body.EndsOn)
	if last.Before(first) || last.Before(f.Today()) {
		return nil, rest.Invalid("ends_on", "Ngày cuối phải từ hôm nay trở đi và không trước ngày bắt đầu.")
	}
	if body.FromAccountID == body.ToAccountID {
		return nil, rest.Invalid("to_account_id", "Trưởng khoa không thể tự ủy quyền cho mình.")
	}

	var id uuid.UUID
	err := f.InTx(ctx, func(db *ent.Client) error {
		// Locked, so two requests can't both find the same days free.
		held, err := db.AccountRole.Query().Where(accountrole.AccountIDEQ(body.FromAccountID), accountrole.RoleIDEQ(body.RoleID),
			accountrole.Or(accountrole.ExpiresAtIsNil(), accountrole.ExpiresAtGT(f.Now()))).ForUpdate().All(ctx)
		if err != nil {
			return err
		}
		if len(held) == 0 {
			return rest.Invalid("role_id", "Người ủy quyền không giữ vai trò này.")
		}
		if err := f.requireQualified(ctx, db, body.ToAccountID, first, last); err != nil {
			return err
		}
		if err := f.requireFile(ctx, db, acc.ID, "document_file_id", &body.DocumentFileID); err != nil {
			return err
		}
		if err := f.requireFile(ctx, db, acc.ID, "approval_file_id", body.ApprovalFileID); err != nil {
			return err
		}
		earlier, err := db.HeadDelegation.Query().
			Where(headdelegation.FromAccountIDEQ(body.FromAccountID), headdelegation.RoleIDEQ(body.RoleID)).All(ctx)
		if err != nil {
			return err
		}
		wanted := &ent.HeadDelegation{StartsAt: care.StartOf(first), EndsAt: care.StartOf(last.AddDate(0, 0, 1))}
		for _, d := range earlier {
			if d.RevokedAt == nil && d.StartsAt.Before(wanted.EndsAt) && wanted.StartsAt.Before(d.EndsAt) {
				return rest.Refuse("delegation_overlaps", "Vai trò này đã được ủy quyền trong một số ngày đã chọn.")
			}
		}
		if body.ApprovalFileID == nil && absenceAround(append(earlier, wanted), first).days() >= longAbsenceDays {
			return rest.Refuse("approval_document_missing", "Vắng từ 90 ngày trở lên phải có văn bản chấp thuận của cơ quan cấp giấy phép.")
		}
		saved, err := db.HeadDelegation.Create().SetFromAccountID(body.FromAccountID).SetToAccountID(body.ToAccountID).
			SetRoleID(body.RoleID).SetStartsAt(wanted.StartsAt).SetEndsAt(wanted.EndsAt).SetDocumentFileID(body.DocumentFileID).
			SetNillableApprovalFileID(body.ApprovalFileID).SetCreatedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
		if err != nil {
			return err
		}
		id = saved.ID
		return audit.By(acc.ID, "head_delegation.created").On("head_delegation", id).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	d, err := withNames(f.DB.HeadDelegation.Query()).Where(headdelegation.IDEQ(id)).Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(delegationBody{toDTO(d)})
}

func (f *Feature) revoke(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	if err := f.RequirePermission(ctx, acc, rbac.HeadDelegationsManage); err != nil {
		return nil, err
	}
	d, err := f.DB.HeadDelegation.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if err := f.requireMayLend(ctx, acc, d.RoleID); err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		revoked, err := db.HeadDelegation.Update().
			Where(headdelegation.IDEQ(d.ID), headdelegation.RevokedAtIsNil(), headdelegation.EndsAtGT(f.Now())).
			SetRevokedAt(f.Now()).Save(ctx)
		if err != nil || revoked == 0 {
			return err
		}
		return audit.By(acc.ID, "head_delegation.revoked").On("head_delegation", d.ID).Record(ctx, db)
	})
}

// requireMayLend wants everything the role gives, held by the account itself: a stand-in can't extend their own time.
func (f *Feature) requireMayLend(ctx context.Context, acc *ent.Account, roleID int64) error {
	if err := f.RequirePermission(ctx, acc, rbac.HeadDelegationsManage); err != nil {
		return err
	}
	return f.Checker.RequireMayChangeRole(ctx, acc, roleID)
}

func (f *Feature) requireQualified(ctx context.Context, db *ent.Client, accountID int64, first, last time.Time) error {
	isActive, err := care.StillWorks(ctx, db, accountID)
	if err != nil {
		return err
	}
	isQualified, err := db.Doctor.Query().Where(
		doctor.AccountIDEQ(accountID), doctor.PractisingSinceLTE(care.AddMonths(first, -minMonthsPractising)),
		doctor.Or(doctor.LicenseExpiresOnIsNil(), doctor.LicenseExpiresOnGTE(last)),
	).Exist(ctx)
	if err != nil {
		return err
	}
	if !isActive || !isQualified {
		return rest.Invalid("to_account_id",
			"Người thay phải là bác sĩ đang hoạt động, hành nghề phục hồi chức năng từ 36 tháng và có chứng chỉ còn hạn đến hết ngày cuối.")
	}
	return nil
}

func (f *Feature) requireFile(ctx context.Context, db *ent.Client, uploaderID int64, field string, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	ok, err := f.Files.IsUsable(ctx, db, *id, "delegation_document", uploaderID)
	if err == nil && !ok {
		return rest.Invalid(field, "Không dùng được tệp này. Hãy tải lên lại.")
	}
	return err
}
