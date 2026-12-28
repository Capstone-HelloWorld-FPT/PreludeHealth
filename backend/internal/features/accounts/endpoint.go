package accounts

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/ent/permissionnode"
	fauth "preludehealth/backend/internal/features/auth"
	froles "preludehealth/backend/internal/features/roles"
	"preludehealth/backend/internal/platform/audit"
	pauth "preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
)

type ManagedAccountDTO struct {
	fauth.AccountDTO
	IsSuperAdmin bool             `json:"is_super_admin" doc:"Listed in the server's SUPER_ADMINS"`
	Roles        []froles.RoleDTO `json:"roles"`
}

// MembershipDTO is a role the account holds; ID is the assignment's own ID.
type MembershipDTO struct {
	ID        int64             `json:"id"`
	Role      froles.RoleDTO    `json:"role"`
	Context   map[string]string `json:"context"`
	ExpiresAt *time.Time        `json:"expires_at,omitempty"`
}

// toManagedAccountDTO needs the account's roles to be loaded.
func toManagedAccountDTO(checker *rbac.Checker, a *ent.Account) ManagedAccountDTO {
	managed := ManagedAccountDTO{
		AccountDTO: fauth.ToAccountDTO(a), IsSuperAdmin: checker.IsSuperAdmin(a), Roles: []froles.RoleDTO{},
	}
	for _, m := range activeMemberships(a) {
		managed.Roles = append(managed.Roles, m.Role)
	}
	return managed
}

func activeMemberships(a *ent.Account) []MembershipDTO {
	now := time.Now()
	memberships := []MembershipDTO{}
	for _, m := range a.Edges.AccountRoles {
		if m.Edges.Role != nil && (m.ExpiresAt == nil || m.ExpiresAt.After(now)) {
			memberships = append(memberships, MembershipDTO{
				ID: m.ID, Role: froles.ToRoleDTO(m.Edges.Role), Context: m.Context, ExpiresAt: m.ExpiresAt,
			})
		}
	}
	return memberships
}

func withRoles(q *ent.AccountRoleQuery) {
	q.WithRole().Order(ent.Asc(accountrole.FieldID))
}

type ListResponse struct {
	Body struct {
		Accounts []ManagedAccountDTO `json:"accounts"`
	}
}

type PathInput struct {
	AccountID int64 `path:"account"`
}

type PermissionsResponse struct {
	Body struct {
		Account           ManagedAccountDTO          `json:"account"`
		Roles             []MembershipDTO            `json:"roles"`
		DirectPermissions []froles.PermissionNodeDTO `json:"direct_permissions"`
		Decisions         []rbac.Decision            `json:"decisions"`
	}
}

type SetPermissionInput struct {
	AccountID int64 `path:"account"`
	Body      struct {
		Node      string            `json:"node" minLength:"1" maxLength:"128"`
		Allowed   *bool             `json:"allowed,omitempty"`
		Context   map[string]string `json:"context,omitempty"`
		ExpiresAt *time.Time        `json:"expires_at,omitempty"`
	}
}

type DeletePermissionInput struct {
	AccountID int64 `path:"account"`
	NodeID    int64 `path:"permission_node"`
}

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

func Register(grp *huma.Group, client *ent.Client, checker *rbac.Checker) {
	huma.Register(grp, huma.Operation{
		OperationID: "accounts-index",
		Method:      http.MethodGet,
		Path:        "/accounts",
		Summary:     "List accounts",
		Tags:        []string{"Accounts"},
	}, func(ctx context.Context, _ *struct{}) (*ListResponse, error) {
		p, _ := pauth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.AccountsView); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: accounts.view")
		}
		rows, err := client.Account.Query().WithAccountRoles(withRoles).Order(ent.Desc(account.FieldID)).Limit(100).All(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to list accounts.")
		}
		resp := &ListResponse{}
		resp.Body.Accounts = make([]ManagedAccountDTO, 0, len(rows))
		for _, a := range rows {
			resp.Body.Accounts = append(resp.Body.Accounts, toManagedAccountDTO(checker, a))
		}
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID: "account-permissions-index",
		Method:      http.MethodGet,
		Path:        "/accounts/{account}/permissions",
		Summary:     "Inspect resolved permissions for an account",
		Tags:        []string{"Accounts"},
	}, func(ctx context.Context, in *PathInput) (*PermissionsResponse, error) {
		p, _ := pauth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.AccountsPermissionsManage, rbac.AccountsView); err != nil {
			return nil, huma.Error403Forbidden("Missing permission.")
		}
		target, err := client.Account.Query().Where(account.IDEQ(in.AccountID)).WithAccountRoles(withRoles).Only(ctx)
		if ent.IsNotFound(err) {
			return nil, huma.Error404NotFound("Account not found.")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to load account.")
		}
		decisions, err := checker.Decisions(ctx, target, rbac.Global())
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to resolve permissions.")
		}
		nodes, err := client.PermissionNode.Query().
			Where(permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeAccount), permissionnode.SubjectIDEQ(target.ID)).
			Order(ent.Asc(permissionnode.FieldNode), ent.Asc(permissionnode.FieldID)).
			All(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to load permissions.")
		}
		resp := &PermissionsResponse{}
		resp.Body.Account = toManagedAccountDTO(checker, target)
		resp.Body.Roles = activeMemberships(target)
		resp.Body.DirectPermissions = make([]froles.PermissionNodeDTO, 0, len(nodes))
		for _, n := range nodes {
			resp.Body.DirectPermissions = append(resp.Body.DirectPermissions, froles.ToPermissionNodeDTO(n))
		}
		resp.Body.Decisions = decisions
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "account-permissions-store",
		Method:        http.MethodPost,
		Path:          "/accounts/{account}/permissions",
		Summary:       "Upsert a direct permission node on an account",
		Tags:          []string{"Accounts"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *SetPermissionInput) (*froles.PermissionResponse, error) {
		p, _ := pauth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.AccountsPermissionsManage); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: accounts.permissions.manage")
		}
		pat := rbac.NewPattern(in.Body.Node)
		if !pat.IsKnown() {
			return nil, huma.Error422UnprocessableEntity("Unknown permission node.")
		}
		if _, err := client.Account.Get(ctx, in.AccountID); err != nil {
			return nil, froles.ChangeError(err, "Account not found.", "Failed to set account permission.")
		}
		if err := checker.RequireMayChangeNode(ctx, p.Account, pat, rbac.Scope(in.Body.Context)); err != nil {
			return nil, froles.ChangeError(err, "Account not found.", "Failed to set account permission.")
		}
		allowed := true
		if in.Body.Allowed != nil {
			allowed = *in.Body.Allowed
		}

		node, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.PermissionNode, error) {
			n, err := rbac.UpsertNode(ctx, tx.Client(), permissionnode.SubjectTypeAccount, in.AccountID, pat, allowed, rbac.Scope(in.Body.Context), in.Body.ExpiresAt)
			if err != nil {
				return nil, err
			}
			if err := audit.By(p.Account.ID, "account.permission_set").On("account", in.AccountID).With(rbac.NodeMetadata(n)).Record(ctx, tx.Client()); err != nil {
				return nil, err
			}
			return n, nil
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to set account permission.")
		}
		resp := &froles.PermissionResponse{}
		resp.Body.Permission = froles.ToPermissionNodeDTO(node)
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "account-permissions-destroy",
		Method:        http.MethodDelete,
		Path:          "/accounts/{account}/permissions/{permission_node}",
		Summary:       "Remove a direct permission node from an account",
		Tags:          []string{"Accounts"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *DeletePermissionInput) (*struct{}, error) {
		p, _ := pauth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.AccountsPermissionsManage); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: accounts.permissions.manage")
		}
		node, err := client.PermissionNode.Query().
			Where(
				permissionnode.IDEQ(in.NodeID),
				permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeAccount),
				permissionnode.SubjectIDEQ(in.AccountID),
			).
			Only(ctx)
		if err == nil {
			err = checker.RequireMayChangeNode(ctx, p.Account, rbac.Pattern(node.Node), rbac.Scope(node.Context))
		}
		if err == nil {
			err = db.WithTx(ctx, client, func(tx *ent.Tx) error {
				if err := tx.PermissionNode.DeleteOneID(node.ID).Exec(ctx); err != nil {
					return err
				}
				return audit.By(p.Account.ID, "account.permission_removed").
					On("account", in.AccountID).
					With(rbac.NodeMetadata(node)).
					Record(ctx, tx.Client())
			})
		}
		if err != nil {
			return nil, froles.ChangeError(err, "Permission node not found.", "Failed to remove account permission.")
		}
		return nil, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "account-roles-store",
		Method:        http.MethodPost,
		Path:          "/accounts/{account}/roles",
		Summary:       "Assign a scoped/expiring role to an account",
		Tags:          []string{"Accounts"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *AssignRoleInput) (*AssignRoleResponse, error) {
		p, _ := pauth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.AccountsRolesManage); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: accounts.roles.manage")
		}
		if _, err := client.Account.Get(ctx, in.AccountID); err != nil {
			return nil, froles.ChangeError(err, "Account not found.", "Failed to assign role.")
		}
		assigned, err := client.Role.Get(ctx, in.Body.RoleID)
		if err != nil {
			return nil, froles.ChangeError(err, "Role not found.", "Failed to assign role.")
		}
		if assigned.Name == rbac.RoleDefault {
			return nil, huma.Error422UnprocessableEntity("Every account already holds the default role.")
		}
		if err := checker.RequireMayChangeRole(ctx, p.Account, assigned.ID); err != nil {
			return nil, froles.ChangeError(err, "Role not found.", "Failed to assign role.")
		}
		scope := rbac.Scope(in.Body.Context).Normalized()
		ar, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.AccountRole, error) {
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
			return nil, huma.Error500InternalServerError("Failed to assign role.")
		}
		resp := &AssignRoleResponse{}
		resp.Body.Assignment = AccountRoleDTO{
			ID: ar.ID, RoleID: ar.RoleID, Context: ar.Context, ExpiresAt: ar.ExpiresAt,
		}
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "account-roles-destroy",
		Method:        http.MethodDelete,
		Path:          "/accounts/{account}/roles/{account_role}",
		Summary:       "Remove a role assignment from an account",
		Tags:          []string{"Accounts"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *RemoveRoleInput) (*struct{}, error) {
		p, _ := pauth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.AccountsRolesManage); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: accounts.roles.manage")
		}
		membership, err := client.AccountRole.Query().
			Where(accountrole.IDEQ(in.AccountRoleID), accountrole.AccountIDEQ(in.AccountID)).
			Only(ctx)
		if err == nil {
			err = checker.RequireMayChangeRole(ctx, p.Account, membership.RoleID)
		}
		if err == nil {
			err = db.WithTx(ctx, client, func(tx *ent.Tx) error {
				if err := tx.AccountRole.DeleteOneID(membership.ID).Exec(ctx); err != nil {
					return err
				}
				return audit.By(p.Account.ID, "account.role_removed").
					On("account", in.AccountID).
					With(map[string]any{"role_id": membership.RoleID}).
					Record(ctx, tx.Client())
			})
		}
		if err != nil {
			return nil, froles.ChangeError(err, "Role assignment not found.", "Failed to remove role.")
		}
		return nil, nil
	})
}
