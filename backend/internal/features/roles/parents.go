package roles

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roleparent"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
)

type RoleParentDTO struct {
	ID           int64             `json:"id"`
	ParentRoleID int64             `json:"parent_role_id"`
	Context      map[string]string `json:"context"`
	ExpiresAt    *time.Time        `json:"expires_at,omitempty"`
}

func toRoleParentDTO(link *ent.RoleParent) RoleParentDTO {
	return RoleParentDTO{ID: link.ID, ParentRoleID: link.ParentRoleID, Context: link.Context, ExpiresAt: link.ExpiresAt}
}

type AddParentInput struct {
	RoleID int64 `path:"role"`
	Body   struct {
		ParentRoleID int64             `json:"parent_role_id"`
		Context      map[string]string `json:"context,omitempty"`
		ExpiresAt    *time.Time        `json:"expires_at,omitempty"`
	}
}

type ParentResponse struct {
	Body struct {
		Parent RoleParentDTO `json:"parent"`
	}
}

type DeleteParentInput struct {
	RoleID       int64 `path:"role"`
	RoleParentID int64 `path:"role_parent"`
}

func (f *Feature) addParent(ctx context.Context, in *AddParentInput) (*ParentResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.update")
	}
	if _, err := f.DB.Role.Get(ctx, in.RoleID); err != nil {
		return nil, ChangeError(ctx, err, "Không tìm thấy vai trò.", "Không gắn được vai trò kế thừa. Hãy thử lại.")
	}
	if err := f.Checker.RequireMayChangeRole(ctx, p.Account, in.Body.ParentRoleID); err != nil {
		return nil, ChangeError(ctx, err, "Không tìm thấy vai trò kế thừa.", "Không gắn được vai trò kế thừa. Hãy thử lại.")
	}
	cycle, err := f.Checker.WouldCreateCycle(ctx, in.RoleID, in.Body.ParentRoleID)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không kiểm tra được quan hệ kế thừa vai trò. Hãy thử lại.")
	}
	if cycle {
		return nil, huma.Error422UnprocessableEntity("Thêm vai trò kế thừa này sẽ tạo ra vòng lặp kế thừa.")
	}

	scope := rbac.Scope(in.Body.Context).Normalized()
	link, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.RoleParent, error) {
		id, err := tx.RoleParent.Create().
			SetRoleID(in.RoleID).
			SetParentRoleID(in.Body.ParentRoleID).
			SetContext(map[string]string(scope)).
			SetNillableExpiresAt(in.Body.ExpiresAt).
			OnConflictColumns(roleparent.FieldRoleID, roleparent.FieldParentRoleID, roleparent.FieldContext).
			Update(func(u *ent.RoleParentUpsert) {
				u.UpdateExpiresAt().UpdateUpdatedAt()
			}).
			ID(ctx)
		if err != nil {
			return nil, err
		}
		saved, err := tx.RoleParent.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if err := audit.By(p.Account.ID, "role.parent_attached").On("role", in.RoleID).With(map[string]any{"parent_role_id": saved.ParentRoleID, "expires_at": saved.ExpiresAt}).Record(ctx, tx.Client()); err != nil {
			return nil, err
		}
		return saved, nil
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Không gắn được vai trò kế thừa. Hãy thử lại.")
	}
	resp := &ParentResponse{}
	resp.Body.Parent = toRoleParentDTO(link)
	return resp, nil
}

func (f *Feature) removeParent(ctx context.Context, in *DeleteParentInput) (*struct{}, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.update")
	}
	link, err := f.DB.RoleParent.Query().
		Where(roleparent.IDEQ(in.RoleParentID), roleparent.RoleIDEQ(in.RoleID)).
		Only(ctx)
	if err == nil {
		err = f.Checker.RequireMayChangeRole(ctx, p.Account, link.ParentRoleID)
	}
	if err == nil {
		err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
			if err := tx.RoleParent.DeleteOneID(link.ID).Exec(ctx); err != nil {
				return err
			}
			return audit.By(p.Account.ID, "role.parent_detached").
				On("role", in.RoleID).
				With(map[string]any{"parent_role_id": link.ParentRoleID}).
				Record(ctx, tx.Client())
		})
	}
	if err != nil {
		return nil, ChangeError(ctx, err, "Không tìm thấy liên kết vai trò kế thừa.", "Không gỡ được vai trò kế thừa. Hãy thử lại.")
	}
	return nil, nil
}
