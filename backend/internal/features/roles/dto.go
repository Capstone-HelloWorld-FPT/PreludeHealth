package roles

import (
	"context"
	"errors"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/ent/roleparent"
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

type RoleParentDTO struct {
	ID           int64             `json:"id"`
	ParentRoleID int64             `json:"parent_role_id"`
	Context      map[string]string `json:"context"`
	ExpiresAt    *time.Time        `json:"expires_at,omitempty"`
}

func toRoleParentDTO(link *ent.RoleParent) RoleParentDTO {
	return RoleParentDTO{ID: link.ID, ParentRoleID: link.ParentRoleID, Context: link.Context, ExpiresAt: link.ExpiresAt}
}

type PermissionNodeDTO struct {
	ID        int64             `json:"id"`
	Node      string            `json:"node"`
	Allowed   bool              `json:"allowed"`
	Context   map[string]string `json:"context"`
	ExpiresAt *time.Time        `json:"expires_at,omitempty"`
}

func ToPermissionNodeDTO(n *ent.PermissionNode) PermissionNodeDTO {
	return PermissionNodeDTO{ID: n.ID, Node: n.Node, Allowed: n.Allowed, Context: n.Context, ExpiresAt: n.ExpiresAt}
}

type RoleDetailDTO struct {
	RoleDTO
	Parents     []RoleParentDTO     `json:"parents"`
	Permissions []PermissionNodeDTO `json:"permissions"`
}

func toRoleDetailDTOs(ctx context.Context, client *ent.Client, rows ...*ent.Role) ([]RoleDetailDTO, error) {
	details := make([]RoleDetailDTO, len(rows))
	byID := make(map[int64]*RoleDetailDTO, len(rows))
	ids := make([]int64, len(rows))
	for i, r := range rows {
		details[i] = RoleDetailDTO{RoleDTO: ToRoleDTO(r), Parents: []RoleParentDTO{}, Permissions: []PermissionNodeDTO{}}
		byID[r.ID], ids[i] = &details[i], r.ID
	}

	links, err := client.RoleParent.Query().
		Where(roleparent.RoleIDIn(ids...)).
		Order(ent.Asc(roleparent.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	for _, link := range links {
		byID[link.RoleID].Parents = append(byID[link.RoleID].Parents, toRoleParentDTO(link))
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

// ChangeError maps the errors of a change to roles or permissions onto HTTP errors.
func ChangeError(err error, notFound, failed string) error {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		return huma.Error403Forbidden("You can only change permissions that you hold yourself.")
	case ent.IsNotFound(err):
		return huma.Error404NotFound(notFound)
	default:
		return huma.Error500InternalServerError(failed)
	}
}
