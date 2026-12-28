package roles

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/ent/roleparent"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/db"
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

// PermissionNodeInput is the shared body for setting a permission node on an account or role.
type PermissionNodeInput struct {
	Node      string            `json:"node" minLength:"1" maxLength:"128"`
	Allowed   *bool             `json:"allowed,omitempty"`
	Context   map[string]string `json:"context,omitempty"`
	ExpiresAt *time.Time        `json:"expires_at,omitempty"`
}

// SetPermissionNode validates, checks privilege escalation, upserts a permission node, and records the audit entry.
func SetPermissionNode(
	ctx context.Context,
	client *ent.Client,
	checker *rbac.Checker,
	actor *ent.Account,
	subjectType permissionnode.SubjectType,
	subjectID int64,
	in PermissionNodeInput,
	auditAction string,
	entityType string,
	notFound string,
	failed string,
) (*PermissionResponse, error) {
	pat := rbac.NewPattern(in.Node)
	if !pat.IsKnown() {
		return nil, huma.Error422UnprocessableEntity("Unknown permission node.")
	}
	if err := checker.RequireMayChangeNode(ctx, actor, pat, rbac.Scope(in.Context)); err != nil {
		return nil, ChangeError(ctx, err, notFound, failed)
	}
	allowed := true
	if in.Allowed != nil {
		allowed = *in.Allowed
	}
	node, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.PermissionNode, error) {
		n, err := rbac.UpsertNode(ctx, tx.Client(), subjectType, subjectID, pat, allowed, rbac.Scope(in.Context), in.ExpiresAt)
		if err != nil {
			return nil, err
		}
		if err := audit.By(actor.ID, auditAction).On(entityType, subjectID).With(rbac.NodeMetadata(n)).Record(ctx, tx.Client()); err != nil {
			return nil, err
		}
		return n, nil
	})
	if err != nil {
		return nil, ChangeError(ctx, err, notFound, failed)
	}
	resp := &PermissionResponse{}
	resp.Body.Permission = ToPermissionNodeDTO(node)
	return resp, nil
}

// DeletePermissionNode removes a permission node after verifying the actor holds it and records the audit entry.
func DeletePermissionNode(
	ctx context.Context,
	client *ent.Client,
	checker *rbac.Checker,
	actor *ent.Account,
	subjectType permissionnode.SubjectType,
	subjectID int64,
	nodeID int64,
	auditAction string,
	entityType string,
	failed string,
) error {
	node, err := client.PermissionNode.Query().
		Where(
			permissionnode.IDEQ(nodeID),
			permissionnode.SubjectTypeEQ(subjectType),
			permissionnode.SubjectIDEQ(subjectID),
		).
		Only(ctx)
	if err == nil {
		err = checker.RequireMayChangeNode(ctx, actor, rbac.Pattern(node.Node), rbac.Scope(node.Context))
	}
	if err == nil {
		err = db.WithTx(ctx, client, func(tx *ent.Tx) error {
			if err := tx.PermissionNode.DeleteOneID(node.ID).Exec(ctx); err != nil {
				return err
			}
			return audit.By(actor.ID, auditAction).
				On(entityType, subjectID).
				With(rbac.NodeMetadata(node)).
				Record(ctx, tx.Client())
		})
	}
	if err != nil {
		return ChangeError(ctx, err, "Permission node not found.", failed)
	}
	return nil
}

// ChangeError maps the errors of a change to roles or permissions onto HTTP errors.
func ChangeError(ctx context.Context, err error, notFound, failed string) error {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		return huma.Error403Forbidden("You can only change permissions that you hold yourself.")
	case ent.IsNotFound(err):
		return huma.Error404NotFound(notFound)
	default:
		slog.ErrorContext(ctx, failed, "err", err)
		return huma.Error500InternalServerError(failed)
	}
}
