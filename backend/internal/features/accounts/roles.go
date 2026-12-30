package accounts

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/internal/features/roles"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
)

type AssignRoleInput struct {
	AccountID int64 `path:"account"`
	Body      struct {
		RoleID    int64             `json:"role_id"`
		Context   map[string]string `json:"context,omitempty"`
		ExpiresAt *time.Time        `json:"expires_at,omitempty"`
	}
}

type AccountRoleDTO struct {
	ID        int64             `json:"id"`
	RoleID    int64             `json:"role_id"`
	Context   map[string]string `json:"context"`
	ExpiresAt *time.Time        `json:"expires_at,omitempty"`
}

type AssignRoleResponse struct {
	Body struct {
		Assignment AccountRoleDTO `json:"assignment"`
	}
}

type RemoveRoleInput struct {
	AccountID     int64 `path:"account"`
	AccountRoleID int64 `path:"account_role"`
}

func (f *Feature) assignRole(ctx context.Context, in *AssignRoleInput) (*AssignRoleResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.AccountsRolesManage); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: accounts.roles.manage")
	}
	if _, err := f.DB.Account.Get(ctx, in.AccountID); err != nil {
		return nil, roles.ChangeError(ctx, err, "Không tìm thấy tài khoản.", "Không gán được vai trò. Hãy thử lại.")
	}
	assigned, err := f.DB.Role.Get(ctx, in.Body.RoleID)
	if err != nil {
		return nil, roles.ChangeError(ctx, err, "Không tìm thấy vai trò.", "Không gán được vai trò. Hãy thử lại.")
	}
	if assigned.Name == rbac.RoleDefault {
		return nil, huma.Error422UnprocessableEntity("Mọi tài khoản đều đã có vai trò mặc định.")
	}
	if err := f.Checker.RequireMayChangeRole(ctx, p.Account, assigned.ID); err != nil {
		return nil, roles.ChangeError(ctx, err, "Không tìm thấy vai trò.", "Không gán được vai trò. Hãy thử lại.")
	}
	scope := rbac.Scope(in.Body.Context).Normalized()
	ar, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.AccountRole, error) {
		id, err := tx.AccountRole.Create().
			SetAccountID(in.AccountID).
			SetRoleID(in.Body.RoleID).
			SetContext(map[string]string(scope)).
			SetNillableExpiresAt(in.Body.ExpiresAt).
			OnConflictColumns(accountrole.FieldAccountID, accountrole.FieldRoleID, accountrole.FieldContext).
			Update(func(u *ent.AccountRoleUpsert) {
				u.UpdateExpiresAt().UpdateUpdatedAt()
			}).
			ID(ctx)
		if err != nil {
			return nil, err
		}
		saved, err := tx.AccountRole.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if err := audit.By(p.Account.ID, "account.role_assigned").On("account", in.AccountID).With(map[string]any{"role_id": saved.RoleID, "context": saved.Context, "expires_at": saved.ExpiresAt}).Record(ctx, tx.Client()); err != nil {
			return nil, err
		}
		return saved, nil
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Không gán được vai trò. Hãy thử lại.")
	}
	resp := &AssignRoleResponse{}
	resp.Body.Assignment = AccountRoleDTO{
		ID: ar.ID, RoleID: ar.RoleID, Context: ar.Context, ExpiresAt: ar.ExpiresAt,
	}
	return resp, nil
}

func (f *Feature) removeRole(ctx context.Context, in *RemoveRoleInput) (*struct{}, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.AccountsRolesManage); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: accounts.roles.manage")
	}
	membership, err := f.DB.AccountRole.Query().
		Where(accountrole.IDEQ(in.AccountRoleID), accountrole.AccountIDEQ(in.AccountID)).
		Only(ctx)
	if err == nil {
		err = f.Checker.RequireMayChangeRole(ctx, p.Account, membership.RoleID)
	}
	if err == nil {
		err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
			if err := tx.AccountRole.DeleteOneID(membership.ID).Exec(ctx); err != nil {
				return err
			}
			ended, err := rbac.EndLending(ctx, tx.Client(), in.AccountID, membership.RoleID)
			if err != nil {
				return err
			}
			for _, d := range ended {
				if err := audit.By(p.Account.ID, "head_delegation.revoked").On("head_delegation", d.ID).Record(ctx, tx.Client()); err != nil {
					return err
				}
			}
			return audit.By(p.Account.ID, "account.role_removed").
				On("account", in.AccountID).
				With(map[string]any{"role_id": membership.RoleID}).
				Record(ctx, tx.Client())
		})
	}
	if err != nil {
		return nil, roles.ChangeError(ctx, err, "Không tìm thấy vai trò đã gán.", "Không gỡ được vai trò. Hãy thử lại.")
	}
	return nil, nil
}
