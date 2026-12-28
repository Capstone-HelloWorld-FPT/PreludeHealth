// Package accounts manages other people's accounts: their permissions and roles.
package accounts

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/features/roles"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/rbac"
)

type Feature struct {
	DB      *ent.Client
	Checker *rbac.Checker
}

func (f *Feature) Register(grp *huma.Group) {
	huma.Register(grp, huma.Operation{
		OperationID: "accounts-index",
		Method:      http.MethodGet,
		Path:        "/accounts",
		Summary:     "List accounts",
		Tags:        []string{"Accounts"},
	}, f.list)

	huma.Register(grp, huma.Operation{
		OperationID: "account-permissions-index",
		Method:      http.MethodGet,
		Path:        "/accounts/{account}/permissions",
		Summary:     "Inspect resolved permissions for an account",
		Tags:        []string{"Accounts"},
	}, f.showPermissions)

	huma.Register(grp, huma.Operation{
		OperationID:   "account-permissions-store",
		Method:        http.MethodPost,
		Path:          "/accounts/{account}/permissions",
		Summary:       "Upsert a direct permission node on an account",
		Tags:          []string{"Accounts"},
		DefaultStatus: http.StatusCreated,
	}, f.setPermission)

	huma.Register(grp, huma.Operation{
		OperationID:   "account-permissions-destroy",
		Method:        http.MethodDelete,
		Path:          "/accounts/{account}/permissions/{permission_node}",
		Summary:       "Remove a direct permission node from an account",
		Tags:          []string{"Accounts"},
		DefaultStatus: http.StatusNoContent,
	}, f.deletePermission)

	huma.Register(grp, huma.Operation{
		OperationID:   "account-roles-store",
		Method:        http.MethodPost,
		Path:          "/accounts/{account}/roles",
		Summary:       "Assign a scoped/expiring role to an account",
		Tags:          []string{"Accounts"},
		DefaultStatus: http.StatusCreated,
	}, f.assignRole)

	huma.Register(grp, huma.Operation{
		OperationID:   "account-roles-destroy",
		Method:        http.MethodDelete,
		Path:          "/accounts/{account}/roles/{account_role}",
		Summary:       "Remove a role assignment from an account",
		Tags:          []string{"Accounts"},
		DefaultStatus: http.StatusNoContent,
	}, f.removeRole)
}

type ManagedAccountDTO struct {
	auth.AccountDTO
	IsSuperAdmin bool            `json:"is_super_admin" doc:"Listed in the server's SUPER_ADMINS"`
	Roles        []roles.RoleDTO `json:"roles"`
}

// MembershipDTO is a role the account holds; ID is the assignment's own ID.
type MembershipDTO struct {
	ID        int64             `json:"id"`
	Role      roles.RoleDTO     `json:"role"`
	Context   map[string]string `json:"context"`
	ExpiresAt *time.Time        `json:"expires_at,omitempty"`
}

// toManagedAccountDTO needs the account's roles to be loaded.
func toManagedAccountDTO(checker *rbac.Checker, a *ent.Account) ManagedAccountDTO {
	managed := ManagedAccountDTO{
		AccountDTO: auth.ToAccountDTO(a), IsSuperAdmin: checker.IsSuperAdmin(a), Roles: []roles.RoleDTO{},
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
				ID: m.ID, Role: roles.ToRoleDTO(m.Edges.Role), Context: m.Context, ExpiresAt: m.ExpiresAt,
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

func (f *Feature) list(ctx context.Context, _ *struct{}) (*ListResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.AccountsView); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: accounts.view")
	}
	rows, err := f.DB.Account.Query().WithAccountRoles(withRoles).Order(ent.Desc(account.FieldID)).Limit(100).All(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tải được danh sách tài khoản. Hãy thử lại.")
	}
	resp := &ListResponse{}
	resp.Body.Accounts = make([]ManagedAccountDTO, 0, len(rows))
	for _, a := range rows {
		resp.Body.Accounts = append(resp.Body.Accounts, toManagedAccountDTO(f.Checker, a))
	}
	return resp, nil
}
