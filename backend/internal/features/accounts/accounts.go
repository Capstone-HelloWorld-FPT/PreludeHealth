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
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	DB        *ent.Client
	Checker   *rbac.Checker
	Passwords *auth.PasswordLinks
	Clinic    *care.Clinic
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

	const tag = "Accounts"
	rest.Add(grp, tag, "accounts-store", http.MethodPost, "/accounts", "Create a staff member's account and email them a link to set its password", 201, f.create)
	rest.Add(grp, tag, "accounts-rename", http.MethodPatch, "/accounts/{account}", "Correct the name of an account", 200, f.rename)
	rest.Add(grp, tag, "account-password-link-send", http.MethodPost, "/accounts/{account}/password-links", "Email the owner a link to set the first password, or a new one", 204, f.sendPasswordLink)
	rest.Add(grp, tag, "account-email-change", http.MethodPost, "/accounts/{account}/email-changes", "Email a new address the link that makes it the sign-in email", 204, f.changeEmail)
	rest.Add(grp, tag, "account-work-lock", http.MethodPut, "/accounts/{account}/work-lock", "Take away everything an account may do as staff", 204, f.lockWork)
	rest.Add(grp, tag, "account-work-unlock", http.MethodDelete, "/accounts/{account}/work-lock", "Give an account its staff permissions back", 204, f.unlockWork)
	rest.Add(grp, tag, "account-violations-list", http.MethodGet, "/accounts/{account}/violations", "List when an account broke the terms of use", 200, f.listViolations)
	rest.Add(grp, tag, "account-violations-record", http.MethodPost, "/accounts/{account}/violations", "Warn the owner of an account, or lock it", 201, f.recordViolation)
	rest.Add(grp, tag, "account-violations-unlock", http.MethodPut, "/accounts/{account}/violations/{violation}/unlock", "Unlock an account", 200, f.unlock)
}

type ManagedAccountDTO struct {
	auth.AccountDTO
	IsSuperAdmin bool            `json:"is_super_admin" doc:"Listed in the server's SUPER_ADMINS"`
	Roles        []roles.RoleDTO `json:"roles"`
	IsWorkLocked bool            `json:"is_work_locked" doc:"They sign in, but may do nothing as staff"`
	// IsAwaitingActivation needs the activation codes to be loaded.
	IsAwaitingActivation bool `json:"is_awaiting_activation" doc:"Created by the clinic, and has no password yet"`
}

// MembershipDTO is a role the account holds; ID is the assignment's own ID.
type MembershipDTO struct {
	ID        int64             `json:"id"`
	Role      roles.RoleDTO     `json:"role"`
	Context   map[string]string `json:"context"`
	ExpiresAt *time.Time        `json:"expires_at,omitempty"`
}

// toManagedAccountDTO needs what withDetails loads.
func toManagedAccountDTO(checker *rbac.Checker, a *ent.Account) ManagedAccountDTO {
	managed := ManagedAccountDTO{
		AccountDTO: auth.ToAccountDTO(a), IsSuperAdmin: checker.IsSuperAdmin(a), Roles: []roles.RoleDTO{},
		IsWorkLocked: a.WorkLockedAt != nil, IsAwaitingActivation: len(a.Edges.VerificationCodes) > 0,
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

func withDetails(q *ent.AccountQuery) *ent.AccountQuery {
	return q.WithAccountRoles(func(q *ent.AccountRoleQuery) { q.WithRole().Order(ent.Asc(accountrole.FieldID)) }).
		WithVerificationCodes(func(q *ent.VerificationCodeQuery) { q.Where(auth.IsUnusedActivation) })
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
	rows, err := withDetails(f.DB.Account.Query()).Order(ent.Desc(account.FieldID)).Limit(100).All(ctx)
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
