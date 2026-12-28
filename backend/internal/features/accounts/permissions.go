package accounts

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/internal/features/roles"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/rbac"
)

type PathInput struct {
	AccountID int64 `path:"account"`
}

type PermissionsResponse struct {
	Body struct {
		Account           ManagedAccountDTO         `json:"account"`
		Roles             []MembershipDTO           `json:"roles"`
		DirectPermissions []roles.PermissionNodeDTO `json:"direct_permissions"`
		Decisions         []rbac.Decision           `json:"decisions"`
	}
}

type SetPermissionInput struct {
	AccountID int64 `path:"account"`
	Body      roles.PermissionNodeInput
}

type DeletePermissionInput struct {
	AccountID int64 `path:"account"`
	NodeID    int64 `path:"permission_node"`
}

func (f *Feature) showPermissions(ctx context.Context, in *PathInput) (*PermissionsResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.AccountsPermissionsManage, rbac.AccountsView); err != nil {
		return nil, huma.Error403Forbidden("Missing permission.")
	}
	target, err := f.DB.Account.Query().Where(account.IDEQ(in.AccountID)).WithAccountRoles(withRoles).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, huma.Error404NotFound("Account not found.")
	}
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to load account.")
	}
	decisions, err := f.Checker.Decisions(ctx, target, rbac.Global())
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to resolve permissions.")
	}
	nodes, err := f.DB.PermissionNode.Query().
		Where(permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeAccount), permissionnode.SubjectIDEQ(target.ID)).
		Order(ent.Asc(permissionnode.FieldNode), ent.Asc(permissionnode.FieldID)).
		All(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to load permissions.")
	}
	resp := &PermissionsResponse{}
	resp.Body.Account = toManagedAccountDTO(f.Checker, target)
	resp.Body.Roles = activeMemberships(target)
	resp.Body.DirectPermissions = make([]roles.PermissionNodeDTO, 0, len(nodes))
	for _, n := range nodes {
		resp.Body.DirectPermissions = append(resp.Body.DirectPermissions, roles.ToPermissionNodeDTO(n))
	}
	resp.Body.Decisions = decisions
	return resp, nil
}

func (f *Feature) setPermission(ctx context.Context, in *SetPermissionInput) (*roles.PermissionResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.AccountsPermissionsManage); err != nil {
		return nil, huma.Error403Forbidden("Missing permission: accounts.permissions.manage")
	}
	if _, err := f.DB.Account.Get(ctx, in.AccountID); err != nil {
		return nil, roles.ChangeError(ctx, err, "Account not found.", "Failed to set account permission.")
	}
	return roles.SetPermissionNode(ctx, f.DB, f.Checker, p.Account, permissionnode.SubjectTypeAccount, in.AccountID, in.Body,
		"account.permission_set", "account", "Account not found.", "Failed to set account permission.")
}

func (f *Feature) deletePermission(ctx context.Context, in *DeletePermissionInput) (*struct{}, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.AccountsPermissionsManage); err != nil {
		return nil, huma.Error403Forbidden("Missing permission: accounts.permissions.manage")
	}
	return nil, roles.DeletePermissionNode(ctx, f.DB, f.Checker, p.Account, permissionnode.SubjectTypeAccount, in.AccountID, in.NodeID,
		"account.permission_removed", "account", "Failed to remove account permission.")
}
