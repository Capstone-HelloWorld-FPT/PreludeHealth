package roles

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
)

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

// PermissionNodeInput is the shared body for setting a permission node on an account or role.
type PermissionNodeInput struct {
	Node      string            `json:"node" minLength:"1" maxLength:"128"`
	Allowed   *bool             `json:"allowed,omitempty"`
	Context   map[string]string `json:"context,omitempty"`
	ExpiresAt *time.Time        `json:"expires_at,omitempty"`
}

type SetPermissionInput struct {
	RoleID int64 `path:"role"`
	Body   PermissionNodeInput
}

type PermissionResponse struct {
	Body struct {
		Permission PermissionNodeDTO `json:"permission"`
	}
}

type DeletePermissionInput struct {
	RoleID int64 `path:"role"`
	NodeID int64 `path:"permission_node"`
}

func (f *Feature) setPermission(ctx context.Context, in *SetPermissionInput) (*PermissionResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.update")
	}
	if _, err := f.DB.Role.Get(ctx, in.RoleID); err != nil {
		return nil, ChangeError(ctx, err, "Không tìm thấy vai trò.", "Không đặt được quyền cho vai trò. Hãy thử lại.")
	}
	return SetPermissionNode(ctx, f.DB, f.Checker, p.Account, permissionnode.SubjectTypeRole, in.RoleID, in.Body,
		"role.permission_set", "role", "Không tìm thấy vai trò.", "Không đặt được quyền cho vai trò. Hãy thử lại.")
}

func (f *Feature) deletePermission(ctx context.Context, in *DeletePermissionInput) (*struct{}, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: roles.update")
	}
	return nil, DeletePermissionNode(ctx, f.DB, f.Checker, p.Account, permissionnode.SubjectTypeRole, in.RoleID, in.NodeID,
		"role.permission_removed", "role", "Không gỡ được quyền khỏi vai trò. Hãy thử lại.")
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
		return nil, huma.Error422UnprocessableEntity("Quyền không hợp lệ.")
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
		return ChangeError(ctx, err, "Không tìm thấy quyền.", failed)
	}
	return nil
}
