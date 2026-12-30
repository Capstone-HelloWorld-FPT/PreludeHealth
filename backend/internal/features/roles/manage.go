package roles

import (
	"context"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/headdelegation"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
)

type CreateInput struct {
	Body struct {
		Name        string  `json:"name" minLength:"2" maxLength:"64"`
		Label       string  `json:"label" minLength:"1" maxLength:"128"`
		Description *string `json:"description,omitempty" maxLength:"512"`
		Weight      int32   `json:"weight"`
	}
}

type UpdateInput struct {
	RoleID int64 `path:"role"`
	Body   struct {
		Label       *string `json:"label,omitempty" minLength:"1" maxLength:"128"`
		Description *string `json:"description,omitempty" maxLength:"512"`
		Weight      *int32  `json:"weight,omitempty"`
	}
}

func (f *Feature) create(ctx context.Context, in *CreateInput) (*DetailResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesCreate); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.create")
	}
	created, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Role, error) {
		r, err := tx.Role.Create().
			SetName(strings.ToLower(strings.TrimSpace(in.Body.Name))).
			SetLabel(strings.TrimSpace(in.Body.Label)).
			SetNillableDescription(in.Body.Description).
			SetWeight(in.Body.Weight).
			Save(ctx)
		if err != nil {
			return nil, err
		}
		if err := audit.By(p.Account.ID, "role.created").On("role", r.ID).Record(ctx, tx.Client()); err != nil {
			return nil, err
		}
		return r, nil
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return nil, huma.Error409Conflict("Tên vai trò đã tồn tại.")
		}
		return nil, huma.Error500InternalServerError("Không tạo được vai trò. Hãy thử lại.")
	}
	return f.detail(ctx, created.ID)
}

func (f *Feature) update(ctx context.Context, in *UpdateInput) (*DetailResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.update")
	}
	// The weight decides which role wins, so changing it can give or take access...
	if in.Body.Weight != nil {
		if err := f.Checker.RequireMayChangeRole(ctx, p.Account, in.RoleID); err != nil {
			return nil, ChangeError(ctx, err, "Không tìm thấy vai trò.", "Không cập nhật được vai trò. Hãy thử lại.")
		}
	}
	updated, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Role, error) {
		upd := tx.Role.UpdateOneID(in.RoleID)
		if in.Body.Label != nil {
			upd.SetLabel(strings.TrimSpace(*in.Body.Label))
		}
		if in.Body.Description != nil {
			upd.SetDescription(*in.Body.Description)
		}
		if in.Body.Weight != nil {
			upd.SetWeight(*in.Body.Weight)
		}
		r, err := upd.Save(ctx)
		if err != nil {
			return nil, err
		}
		if err := audit.By(p.Account.ID, "role.updated").On("role", r.ID).Record(ctx, tx.Client()); err != nil {
			return nil, err
		}
		return r, nil
	})
	if ent.IsNotFound(err) {
		return nil, huma.Error404NotFound("Không tìm thấy vai trò.")
	}
	if err != nil {
		return nil, huma.Error500InternalServerError("Không cập nhật được vai trò. Hãy thử lại.")
	}
	return f.detail(ctx, updated.ID)
}

func (f *Feature) destroy(ctx context.Context, in *PathInput) (*struct{}, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesDelete); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.delete")
	}
	r, err := f.DB.Role.Get(ctx, in.RoleID)
	if ent.IsNotFound(err) {
		return nil, huma.Error404NotFound("Không tìm thấy vai trò.")
	}
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tải được vai trò. Hãy thử lại.")
	}
	if r.Name == rbac.RoleDefault {
		return nil, huma.Error409Conflict("Không thể xóa vai trò tài khoản mặc định.")
	}
	if err := f.Checker.RequireMayChangeRole(ctx, p.Account, r.ID); err != nil {
		return nil, ChangeError(ctx, err, "Không tìm thấy vai trò.", "Không xóa được vai trò. Hãy thử lại.")
	}
	// Who stood in for the department head, and on which document, has to stay on record.
	wasLent, err := f.DB.HeadDelegation.Query().Where(headdelegation.RoleIDEQ(r.ID)).Exist(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không xóa được vai trò. Hãy thử lại.")
	}
	if wasLent {
		return nil, huma.Error409Conflict("Vai trò này từng được ủy quyền nên phải giữ lại. Hãy gỡ các quyền của nó thay vì xóa.")
	}
	err = db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		// The database removes its links and assignments, but nodes only name their subject...
		_, err := tx.PermissionNode.Delete().
			Where(permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeRole), permissionnode.SubjectIDEQ(r.ID)).
			Exec(ctx)
		if err != nil {
			return err
		}
		if err := tx.Role.DeleteOneID(r.ID).Exec(ctx); err != nil {
			return err
		}
		return audit.By(p.Account.ID, "role.deleted").On("role", r.ID).Record(ctx, tx.Client())
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Không xóa được vai trò. Hãy thử lại.")
	}
	return nil, nil
}
