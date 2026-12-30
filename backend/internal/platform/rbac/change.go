package rbac

import (
	"context"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/role"
)

// RequireMayChangeNode refuses changes to permissions the actor doesn't hold, so nobody can raise their own access or
// anyone else's above their own. It covers denials too, because removing one gives access.
func (c *Checker) RequireMayChangeNode(ctx context.Context, actor *ent.Account, node Pattern, scope Scope) error {
	return c.requireHolds(ctx, actor, []Grant{{Pattern: node, Scope: scope.Normalized()}})
}

// RequireMayChangeRole applies the same rule to everything the role grants or denies, itself or through its parents.
// Use it before assigning, removing, linking, reweighting or deleting a role.
func (c *Checker) RequireMayChangeRole(ctx context.Context, actor *ent.Account, roleID int64) error {
	now := time.Now()
	r, err := c.DB.Role.Query().Where(role.IDEQ(roleID)).Only(ctx)
	if err != nil {
		return err
	}
	grants, err := c.roleGrants(ctx, []activeRole{{role: r, scope: Global()}}, now)
	if err != nil {
		return err
	}
	return c.requireHolds(ctx, actor, grants)
}

func (c *Checker) requireHolds(ctx context.Context, actor *ent.Account, changed []Grant) error {
	if c.IsSuperAdmin(actor) {
		return nil
	}
	now := time.Now()
	held, err := c.grantsOf(ctx, actor.ID, now)
	if err != nil {
		return err
	}
	// What is lent can't be handed on, or a stand-in could keep it after the delegation ends.
	held = own(held)
	for _, change := range changed {
		for _, perm := range All() {
			if _, covers := change.Pattern.coverageOf(perm); covers && !Resolve(held, perm, change.Scope, now).Allowed {
				return ErrForbidden
			}
		}
	}
	return nil
}

// NodeMetadata describes a permission node for the audit log.
func NodeMetadata(n *ent.PermissionNode) map[string]any {
	return map[string]any{"node": n.Node, "allowed": n.Allowed, "context": n.Context, "expires_at": n.ExpiresAt}
}
