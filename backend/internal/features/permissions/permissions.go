// Package permissions tells what permissions exist, and which ones the caller has.
package permissions

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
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
		OperationID: "permissions-catalog",
		Method:      http.MethodGet,
		Path:        "/permissions/catalog",
		Summary:     "List all permission modules, wildcards, and definitions",
		Tags:        []string{"Permissions"},
	}, f.catalog)

	huma.Register(grp, huma.Operation{
		OperationID: "me-roles",
		Method:      http.MethodGet,
		Path:        "/me/roles",
		Summary:     "List the authenticated account's active roles and resolved permissions",
		Tags:        []string{"Permissions"},
	}, f.myRoles)
}

type CatalogResponse struct {
	Body rbac.Catalog
}

func (f *Feature) catalog(_ context.Context, _ *struct{}) (*CatalogResponse, error) {
	return &CatalogResponse{Body: rbac.NewCatalog()}, nil
}

type MyRolesResponse struct {
	Body struct {
		Roles       []roles.RoleDTO `json:"roles"`
		Permissions []rbac.Decision `json:"permissions"`
	}
}

func (f *Feature) myRoles(ctx context.Context, _ *struct{}) (*MyRolesResponse, error) {
	p, _ := authn.FromContext(ctx)
	assignments, err := p.Account.QueryAccountRoles().WithRole().All(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tải được vai trò. Hãy thử lại.")
	}
	now := time.Now()
	resp := &MyRolesResponse{}
	resp.Body.Roles = make([]roles.RoleDTO, 0, len(assignments))
	for _, a := range assignments {
		if a.ExpiresAt != nil && !a.ExpiresAt.After(now) {
			continue
		}
		if a.Edges.Role != nil {
			resp.Body.Roles = append(resp.Body.Roles, roles.ToRoleDTO(a.Edges.Role))
		}
	}
	decisions, err := f.Checker.Decisions(ctx, p.Account, rbac.Global())
	if err != nil {
		return nil, huma.Error500InternalServerError("Không xác định được quyền. Hãy thử lại.")
	}
	resp.Body.Permissions = decisions
	return resp, nil
}
