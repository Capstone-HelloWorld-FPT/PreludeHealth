// Package roles manages roles, their permissions, and the roles they inherit from.
package roles

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/rbac"
)

type Feature struct {
	DB      *ent.Client
	Checker *rbac.Checker
}

func (f *Feature) Register(grp *huma.Group) {
	huma.Register(grp, huma.Operation{
		OperationID: "roles-index",
		Method:      http.MethodGet,
		Path:        "/roles",
		Summary:     "List all roles",
		Tags:        []string{"Roles"},
	}, f.list)

	huma.Register(grp, huma.Operation{
		OperationID:   "roles-store",
		Method:        http.MethodPost,
		Path:          "/roles",
		Summary:       "Create a new role",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusCreated,
	}, f.create)

	huma.Register(grp, huma.Operation{
		OperationID: "roles-show",
		Method:      http.MethodGet,
		Path:        "/roles/{role}",
		Summary:     "Show role details, parent links, and permission nodes",
		Tags:        []string{"Roles"},
	}, f.show)

	huma.Register(grp, huma.Operation{
		OperationID: "roles-update",
		Method:      http.MethodPatch,
		Path:        "/roles/{role}",
		Summary:     "Update role metadata",
		Tags:        []string{"Roles"},
	}, f.update)

	huma.Register(grp, huma.Operation{
		OperationID:   "roles-destroy",
		Method:        http.MethodDelete,
		Path:          "/roles/{role}",
		Summary:       "Delete a role",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusNoContent,
	}, f.destroy)

	huma.Register(grp, huma.Operation{
		OperationID:   "role-permissions-store",
		Method:        http.MethodPost,
		Path:          "/roles/{role}/permissions",
		Summary:       "Upsert a permission node on a role",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusCreated,
	}, f.setPermission)

	huma.Register(grp, huma.Operation{
		OperationID:   "role-permissions-destroy",
		Method:        http.MethodDelete,
		Path:          "/roles/{role}/permissions/{permission_node}",
		Summary:       "Remove a permission node from a role",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusNoContent,
	}, f.deletePermission)

	huma.Register(grp, huma.Operation{
		OperationID:   "role-parents-store",
		Method:        http.MethodPost,
		Path:          "/roles/{role}/parents",
		Summary:       "Attach a scoped/expiring parent role (with cycle check)",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusCreated,
	}, f.addParent)

	huma.Register(grp, huma.Operation{
		OperationID:   "role-parents-destroy",
		Method:        http.MethodDelete,
		Path:          "/roles/{role}/parents/{role_parent}",
		Summary:       "Detach a parent role link",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusNoContent,
	}, f.removeParent)
}

// ChangeError maps the errors of a change to roles or permissions onto HTTP errors.
func ChangeError(ctx context.Context, err error, notFound, failed string) error {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		return huma.Error403Forbidden("Bạn chỉ có thể thay đổi những quyền mà chính bạn đang có.")
	case ent.IsNotFound(err):
		return huma.Error404NotFound(notFound)
	default:
		slog.ErrorContext(ctx, failed, "err", err)
		return huma.Error500InternalServerError(failed)
	}
}
