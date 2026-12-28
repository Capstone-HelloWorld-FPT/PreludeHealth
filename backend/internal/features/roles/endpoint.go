package roles

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/ent/role"
	"preludehealth/backend/ent/roleparent"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
)

type ListResponse struct {
	Body struct {
		Roles []RoleDetailDTO `json:"roles"`
	}
}

type CreateInput struct {
	Body struct {
		Name        string  `json:"name" minLength:"2" maxLength:"64"`
		Label       string  `json:"label" minLength:"1" maxLength:"128"`
		Description *string `json:"description,omitempty" maxLength:"512"`
		Weight      int32   `json:"weight"`
	}
}

type DetailResponse struct {
	Body struct {
		Role RoleDetailDTO `json:"role"`
	}
}

type PathInput struct {
	RoleID int64 `path:"role"`
}

type UpdateInput struct {
	RoleID int64 `path:"role"`
	Body   struct {
		Label       *string `json:"label,omitempty" minLength:"1" maxLength:"128"`
		Description *string `json:"description,omitempty" maxLength:"512"`
		Weight      *int32  `json:"weight,omitempty"`
	}
}

type SetPermissionInput struct {
	RoleID int64 `path:"role"`
	Body   struct {
		Node      string            `json:"node" minLength:"1" maxLength:"128"`
		Allowed   *bool             `json:"allowed,omitempty"`
		Context   map[string]string `json:"context,omitempty"`
		ExpiresAt *time.Time        `json:"expires_at,omitempty"`
	}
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

type AddParentInput struct {
	RoleID int64 `path:"role"`
	Body   struct {
		ParentRoleID int64             `json:"parent_role_id"`
		Context      map[string]string `json:"context,omitempty"`
		ExpiresAt    *time.Time        `json:"expires_at,omitempty"`
	}
}

type ParentResponse struct {
	Body struct {
		Parent RoleParentDTO `json:"parent"`
	}
}

type DeleteParentInput struct {
	RoleID       int64 `path:"role"`
	RoleParentID int64 `path:"role_parent"`
}

func detail(ctx context.Context, client *ent.Client, r *ent.Role) (*DetailResponse, error) {
	details, err := toRoleDetailDTOs(ctx, client, r)
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to load role.")
	}
	resp := &DetailResponse{}
	resp.Body.Role = details[0]
	return resp, nil
}

func Register(grp *huma.Group, client *ent.Client, checker *rbac.Checker) {
	huma.Register(grp, huma.Operation{
		OperationID: "roles-index",
		Method:      http.MethodGet,
		Path:        "/roles",
		Summary:     "List all roles",
		Tags:        []string{"Roles"},
	}, func(ctx context.Context, _ *struct{}) (*ListResponse, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesView); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.view")
		}
		rows, err := client.Role.Query().Order(ent.Desc(role.FieldWeight), ent.Asc(role.FieldName)).All(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to list roles.")
		}
		resp := &ListResponse{}
		if resp.Body.Roles, err = toRoleDetailDTOs(ctx, client, rows...); err != nil {
			return nil, huma.Error500InternalServerError("Failed to list roles.")
		}
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "roles-store",
		Method:        http.MethodPost,
		Path:          "/roles",
		Summary:       "Create a new role",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *CreateInput) (*DetailResponse, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesCreate); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.create")
		}
		created, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.Role, error) {
			r, err := tx.Role.Create().
				SetName(strings.ToLower(strings.TrimSpace(in.Body.Name))).
				SetLabel(strings.TrimSpace(in.Body.Label)).
				SetNillableDescription(in.Body.Description).
				SetWeight(in.Body.Weight).
				Save(ctx)
			if err != nil {
				return nil, err
			}
			if err := audit.By(p.Account.ID, "role.created").On("role", r.ID).Record(ctx, tx.Client()); err != nil {
				return nil, err
			}
			return r, nil
		})
		if err != nil {
			if ent.IsConstraintError(err) {
				return nil, huma.Error409Conflict("Role name already exists.")
			}
			return nil, huma.Error500InternalServerError("Failed to create role.")
		}
		return detail(ctx, client, created)
	})

	huma.Register(grp, huma.Operation{
		OperationID: "roles-show",
		Method:      http.MethodGet,
		Path:        "/roles/{role}",
		Summary:     "Show role details, parent links, and permission nodes",
		Tags:        []string{"Roles"},
	}, func(ctx context.Context, in *PathInput) (*DetailResponse, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesView); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.view")
		}
		r, err := client.Role.Get(ctx, in.RoleID)
		if ent.IsNotFound(err) {
			return nil, huma.Error404NotFound("Role not found.")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to load role.")
		}
		return detail(ctx, client, r)
	})

	huma.Register(grp, huma.Operation{
		OperationID: "roles-update",
		Method:      http.MethodPatch,
		Path:        "/roles/{role}",
		Summary:     "Update role metadata",
		Tags:        []string{"Roles"},
	}, func(ctx context.Context, in *UpdateInput) (*DetailResponse, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.update")
		}
		// The weight decides which role wins, so changing it can give or take access...
		if in.Body.Weight != nil {
			if err := checker.RequireMayChangeRole(ctx, p.Account, in.RoleID); err != nil {
				return nil, ChangeError(err, "Role not found.", "Failed to update role.")
			}
		}
		updated, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.Role, error) {
			upd := tx.Role.UpdateOneID(in.RoleID)
			if in.Body.Label != nil {
				upd.SetLabel(strings.TrimSpace(*in.Body.Label))
			}
			if in.Body.Description != nil {
				upd.SetDescription(*in.Body.Description)
			}
			if in.Body.Weight != nil {
				upd.SetWeight(*in.Body.Weight)
			}
			r, err := upd.Save(ctx)
			if err != nil {
				return nil, err
			}
			if err := audit.By(p.Account.ID, "role.updated").On("role", r.ID).Record(ctx, tx.Client()); err != nil {
				return nil, err
			}
			return r, nil
		})
		if ent.IsNotFound(err) {
			return nil, huma.Error404NotFound("Role not found.")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to update role.")
		}
		return detail(ctx, client, updated)
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "roles-destroy",
		Method:        http.MethodDelete,
		Path:          "/roles/{role}",
		Summary:       "Delete a role",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *PathInput) (*struct{}, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesDelete); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.delete")
		}
		r, err := client.Role.Get(ctx, in.RoleID)
		if ent.IsNotFound(err) {
			return nil, huma.Error404NotFound("Role not found.")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to load role.")
		}
		if r.Name == rbac.RoleDefault {
			return nil, huma.Error409Conflict("The default account role cannot be deleted.")
		}
		if err := checker.RequireMayChangeRole(ctx, p.Account, r.ID); err != nil {
			return nil, ChangeError(err, "Role not found.", "Failed to delete role.")
		}
		err = db.WithTx(ctx, client, func(tx *ent.Tx) error {
			// The database removes its links and assignments, but nodes only name their subject...
			_, err := tx.PermissionNode.Delete().
				Where(permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeRole), permissionnode.SubjectIDEQ(r.ID)).
				Exec(ctx)
			if err != nil {
				return err
			}
			if err := tx.Role.DeleteOneID(r.ID).Exec(ctx); err != nil {
				return err
			}
			return audit.By(p.Account.ID, "role.deleted").On("role", r.ID).Record(ctx, tx.Client())
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to delete role.")
		}
		return nil, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "role-permissions-store",
		Method:        http.MethodPost,
		Path:          "/roles/{role}/permissions",
		Summary:       "Upsert a permission node on a role",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *SetPermissionInput) (*PermissionResponse, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.update")
		}
		pat := rbac.NewPattern(in.Body.Node)
		if !pat.IsKnown() {
			return nil, huma.Error422UnprocessableEntity("Unknown permission node.")
		}
		if _, err := client.Role.Get(ctx, in.RoleID); err != nil {
			return nil, ChangeError(err, "Role not found.", "Failed to set role permission.")
		}
		if err := checker.RequireMayChangeNode(ctx, p.Account, pat, rbac.Scope(in.Body.Context)); err != nil {
			return nil, ChangeError(err, "Role not found.", "Failed to set role permission.")
		}
		allowed := true
		if in.Body.Allowed != nil {
			allowed = *in.Body.Allowed
		}

		node, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.PermissionNode, error) {
			n, err := rbac.UpsertNode(ctx, tx.Client(), permissionnode.SubjectTypeRole, in.RoleID, pat, allowed, rbac.Scope(in.Body.Context), in.Body.ExpiresAt)
			if err != nil {
				return nil, err
			}
			if err := audit.By(p.Account.ID, "role.permission_set").On("role", in.RoleID).With(rbac.NodeMetadata(n)).Record(ctx, tx.Client()); err != nil {
				return nil, err
			}
			return n, nil
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to set role permission.")
		}
		resp := &PermissionResponse{}
		resp.Body.Permission = ToPermissionNodeDTO(node)
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "role-permissions-destroy",
		Method:        http.MethodDelete,
		Path:          "/roles/{role}/permissions/{permission_node}",
		Summary:       "Remove a permission node from a role",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *DeletePermissionInput) (*struct{}, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.update")
		}
		node, err := client.PermissionNode.Query().
			Where(
				permissionnode.IDEQ(in.NodeID),
				permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeRole),
				permissionnode.SubjectIDEQ(in.RoleID),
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
				return audit.By(p.Account.ID, "role.permission_removed").
					On("role", in.RoleID).
					With(rbac.NodeMetadata(node)).
					Record(ctx, tx.Client())
			})
		}
		if err != nil {
			return nil, ChangeError(err, "Permission node not found.", "Failed to remove role permission.")
		}
		return nil, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "role-parents-store",
		Method:        http.MethodPost,
		Path:          "/roles/{role}/parents",
		Summary:       "Attach a scoped/expiring parent role (with cycle check)",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *AddParentInput) (*ParentResponse, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.update")
		}
		if _, err := client.Role.Get(ctx, in.RoleID); err != nil {
			return nil, ChangeError(err, "Role not found.", "Failed to attach parent role.")
		}
		if err := checker.RequireMayChangeRole(ctx, p.Account, in.Body.ParentRoleID); err != nil {
			return nil, ChangeError(err, "Parent role not found.", "Failed to attach parent role.")
		}
		cycle, err := checker.WouldCreateCycle(ctx, in.RoleID, in.Body.ParentRoleID)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to check role inheritance.")
		}
		if cycle {
			return nil, huma.Error422UnprocessableEntity("Adding this parent role would create an inheritance cycle.")
		}

		scope := rbac.Scope(in.Body.Context).Normalized()
		link, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.RoleParent, error) {
			id, err := tx.RoleParent.Create().
				SetRoleID(in.RoleID).
				SetParentRoleID(in.Body.ParentRoleID).
				SetContext(map[string]string(scope)).
				SetNillableExpiresAt(in.Body.ExpiresAt).
				OnConflictColumns(roleparent.FieldRoleID, roleparent.FieldParentRoleID, roleparent.FieldContext).
				Update(func(u *ent.RoleParentUpsert) {
					u.UpdateExpiresAt().UpdateUpdatedAt()
				}).
				ID(ctx)
			if err != nil {
				return nil, err
			}
			saved, err := tx.RoleParent.Get(ctx, id)
			if err != nil {
				return nil, err
			}
			if err := audit.By(p.Account.ID, "role.parent_attached").On("role", in.RoleID).With(map[string]any{"parent_role_id": saved.ParentRoleID, "expires_at": saved.ExpiresAt}).Record(ctx, tx.Client()); err != nil {
				return nil, err
			}
			return saved, nil
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to attach parent role.")
		}
		resp := &ParentResponse{}
		resp.Body.Parent = toRoleParentDTO(link)
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "role-parents-destroy",
		Method:        http.MethodDelete,
		Path:          "/roles/{role}/parents/{role_parent}",
		Summary:       "Detach a parent role link",
		Tags:          []string{"Roles"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *DeleteParentInput) (*struct{}, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.RolesUpdate); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: roles.update")
		}
		link, err := client.RoleParent.Query().
			Where(roleparent.IDEQ(in.RoleParentID), roleparent.RoleIDEQ(in.RoleID)).
			Only(ctx)
		if err == nil {
			err = checker.RequireMayChangeRole(ctx, p.Account, link.ParentRoleID)
		}
		if err == nil {
			err = db.WithTx(ctx, client, func(tx *ent.Tx) error {
				if err := tx.RoleParent.DeleteOneID(link.ID).Exec(ctx); err != nil {
					return err
				}
				return audit.By(p.Account.ID, "role.parent_detached").
					On("role", in.RoleID).
					With(map[string]any{"parent_role_id": link.ParentRoleID}).
					Record(ctx, tx.Client())
			})
		}
		if err != nil {
			return nil, ChangeError(err, "Role parent link not found.", "Failed to detach parent role.")
		}
		return nil, nil
	})
}
