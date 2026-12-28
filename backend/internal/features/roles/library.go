package roles

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/ent/role"
	"preludehealth/backend/ent/roleparent"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/rbac"
)

type RoleDTO struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Label       string    `json:"label"`
	Description *string   `json:"description,omitempty"`
	Weight      int32     `json:"weight"`
	IsDefault   bool      `json:"is_default" doc:"Every account holds this role, so it can't be assigned or deleted"`
	CreatedAt   time.Time `json:"created_at"`
}

func ToRoleDTO(r *ent.Role) RoleDTO {
	return RoleDTO{
		ID:          r.ID,
		Name:        r.Name,
		Label:       r.Label,
		Description: r.Description,
		Weight:      r.Weight,
		IsDefault:   r.Name == rbac.RoleDefault,
		CreatedAt:   r.CreatedAt,
	}
}

type RoleDetailDTO struct {
	RoleDTO
	Parents     []RoleParentDTO     `json:"parents"`
	Permissions []PermissionNodeDTO `json:"permissions"`
}

func withParentLinks(q *ent.RoleParentQuery) {
	q.Order(ent.Asc(roleparent.FieldID))
}

func toRoleDetailDTOs(ctx context.Context, client *ent.Client, rows ...*ent.Role) ([]RoleDetailDTO, error) {
	if len(rows) == 0 {
		return []RoleDetailDTO{}, nil
	}
	details := make([]RoleDetailDTO, len(rows))
	byID := make(map[int64]*RoleDetailDTO, len(rows))
	ids := make([]int64, len(rows))
	for i, r := range rows {
		parents := make([]RoleParentDTO, 0, len(r.Edges.ParentLinks))
		for _, link := range r.Edges.ParentLinks {
			parents = append(parents, toRoleParentDTO(link))
		}
		details[i] = RoleDetailDTO{RoleDTO: ToRoleDTO(r), Parents: parents, Permissions: []PermissionNodeDTO{}}
		byID[r.ID], ids[i] = &details[i], r.ID
	}

	nodes, err := client.PermissionNode.Query().
		Where(permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeRole), permissionnode.SubjectIDIn(ids...)).
		Order(ent.Asc(permissionnode.FieldNode), ent.Asc(permissionnode.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		byID[n.SubjectID].Permissions = append(byID[n.SubjectID].Permissions, ToPermissionNodeDTO(n))
	}
	return details, nil
}

type ListResponse struct {
	Body struct {
		Roles []RoleDetailDTO `json:"roles"`
	}
}

type PathInput struct {
	RoleID int64 `path:"role"`
}

type DetailResponse struct {
	Body struct {
		Role RoleDetailDTO `json:"role"`
	}
}

func (f *Feature) list(ctx context.Context, _ *struct{}) (*ListResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesView); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.view")
	}
	rows, err := f.DB.Role.Query().WithParentLinks(withParentLinks).Order(ent.Desc(role.FieldWeight), ent.Asc(role.FieldName)).All(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tải được danh sách vai trò. Hãy thử lại.")
	}
	resp := &ListResponse{}
	if resp.Body.Roles, err = toRoleDetailDTOs(ctx, f.DB, rows...); err != nil {
		return nil, huma.Error500InternalServerError("Không tải được danh sách vai trò. Hãy thử lại.")
	}
	return resp, nil
}

func (f *Feature) show(ctx context.Context, in *PathInput) (*DetailResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesView); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.view")
	}
	return f.detail(ctx, in.RoleID)
}

func (f *Feature) detail(ctx context.Context, roleID int64) (*DetailResponse, error) {
	r, err := f.DB.Role.Query().Where(role.IDEQ(roleID)).WithParentLinks(withParentLinks).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, huma.Error404NotFound("Không tìm thấy vai trò.")
	}
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tải được vai trò. Hãy thử lại.")
	}
	details, err := toRoleDetailDTOs(ctx, f.DB, r)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tải được vai trò. Hãy thử lại.")
	}
	resp := &DetailResponse{}
	resp.Body.Role = details[0]
	return resp, nil
}
