package permissions

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/role"
	fauth "preludehealth/backend/internal/features/auth"
	froles "preludehealth/backend/internal/features/roles"
	"preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/rbac"
)

type CatalogResponse struct {
	Body rbac.Catalog
}

type MyRolesResponse struct {
	Body struct {
		Roles       []froles.RoleDTO `json:"roles"`
		Permissions []rbac.Decision  `json:"permissions"`
	}
}

type AuditLogDTO struct {
	ID         uuid.UUID      `json:"id"`
	AccountID  *int64         `json:"account_id,omitempty"`
	Action     string         `json:"action"`
	Result     string         `json:"result"`
	EntityType *string        `json:"entity_type,omitempty"`
	EntityID   *string        `json:"entity_id,omitempty"`
	Metadata   map[string]any `json:"metadata"`
	Actor      *PersonDTO     `json:"actor,omitempty" doc:"Who did it, while their account exists"`
	Target     *string        `json:"target,omitempty" doc:"The name of the account or role it changed, while that exists"`
	OccurredAt time.Time      `json:"occurred_at"`
}

type PersonDTO struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

type AuditLogsResponse struct {
	Body struct {
		Logs  []AuditLogDTO `json:"logs"`
		Limit int           `json:"limit" doc:"The newest logs are returned, at most this many"`
	}
}

const maxAuditLogs = 100

type Feature struct {
	DB      *ent.Client
	Checker *rbac.Checker
}

func (f *Feature) Register(grp *huma.Group) {
	client, checker := f.DB, f.Checker
	huma.Register(grp, huma.Operation{
		OperationID: "permissions-catalog",
		Method:      http.MethodGet,
		Path:        "/permissions/catalog",
		Summary:     "List all permission modules, wildcards, and definitions",
		Tags:        []string{"Permissions"},
	}, func(_ context.Context, _ *struct{}) (*CatalogResponse, error) {
		return &CatalogResponse{Body: rbac.NewCatalog()}, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID: "me-roles",
		Method:      http.MethodGet,
		Path:        "/me/roles",
		Summary:     "List the authenticated account's active roles and resolved permissions",
		Tags:        []string{"Permissions"},
	}, func(ctx context.Context, _ *struct{}) (*MyRolesResponse, error) {
		p, _ := auth.FromContext(ctx)
		assignments, err := p.Account.QueryAccountRoles().WithRole().All(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to load roles.")
		}
		now := time.Now()
		resp := &MyRolesResponse{}
		resp.Body.Roles = make([]froles.RoleDTO, 0, len(assignments))
		for _, a := range assignments {
			if a.ExpiresAt != nil && !a.ExpiresAt.After(now) {
				continue
			}
			if a.Edges.Role != nil {
				resp.Body.Roles = append(resp.Body.Roles, froles.ToRoleDTO(a.Edges.Role))
			}
		}
		decisions, err := checker.Decisions(ctx, p.Account, rbac.Global())
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to resolve permissions.")
		}
		resp.Body.Permissions = decisions
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID: "audit-logs-index",
		Method:      http.MethodGet,
		Path:        "/audit-logs",
		Summary:     "List recent append-only access logs",
		Tags:        []string{"Audit"},
	}, func(ctx context.Context, _ *struct{}) (*AuditLogsResponse, error) {
		p, _ := auth.FromContext(ctx)
		if err := checker.RequireAny(ctx, p.Account, rbac.AuditLogsView); err != nil {
			return nil, huma.Error403Forbidden("Missing permission: audit_logs.view")
		}
		rows, err := client.AccessLog.Query().Order(ent.Desc(accesslog.FieldOccurredAt)).Limit(maxAuditLogs).All(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to load audit logs.")
		}
		resp := &AuditLogsResponse{}
		people, roleLabels, err := namesIn(ctx, client, rows)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to load audit logs.")
		}
		resp.Body.Limit = maxAuditLogs
		resp.Body.Logs = make([]AuditLogDTO, 0, len(rows))
		for _, row := range rows {
			var actor *PersonDTO
			if row.AccountID != nil {
				actor = people[*row.AccountID]
			}
			resp.Body.Logs = append(resp.Body.Logs, AuditLogDTO{
				ID:         row.ID,
				AccountID:  row.AccountID,
				Action:     row.Action,
				Result:     string(row.Result),
				EntityType: row.EntityType,
				EntityID:   row.EntityID,
				Metadata:   row.Metadata,
				OccurredAt: row.OccurredAt,
				Actor:      actor,
				Target:     targetName(row, people, roleLabels),
			})
		}
		return resp, nil
	})
}

// namesIn loads the accounts and role labels that the logs mention, by ID.
func namesIn(ctx context.Context, client *ent.Client, logs []*ent.AccessLog) (map[int64]*PersonDTO, map[int64]string, error) {
	var accountIDs, roleIDs []int64
	for _, log := range logs {
		if log.AccountID != nil {
			accountIDs = append(accountIDs, *log.AccountID)
		}
		switch entityType, id := entity(log); entityType {
		case "account":
			accountIDs = append(accountIDs, id)
		case "role":
			roleIDs = append(roleIDs, id)
		}
	}

	people := make(map[int64]*PersonDTO)
	if len(accountIDs) > 0 {
		slices.Sort(accountIDs)
		accountIDs = slices.Compact(accountIDs)
		accounts, err := client.Account.Query().Where(account.IDIn(accountIDs...)).All(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, a := range accounts {
			people[a.ID] = &PersonDTO{ID: a.ID, FullName: fauth.FullName(a), Email: a.Email}
		}
	}

	labels := make(map[int64]string)
	if len(roleIDs) > 0 {
		slices.Sort(roleIDs)
		roleIDs = slices.Compact(roleIDs)
		roles, err := client.Role.Query().Where(role.IDIn(roleIDs...)).All(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, r := range roles {
			labels[r.ID] = r.Label
		}
	}
	return people, labels, nil
}

func entity(log *ent.AccessLog) (string, int64) {
	if log.EntityType == nil || log.EntityID == nil {
		return "", 0
	}
	id, err := strconv.ParseInt(*log.EntityID, 10, 64)
	if err != nil {
		return "", 0
	}
	return *log.EntityType, id
}

func targetName(log *ent.AccessLog, people map[int64]*PersonDTO, roleLabels map[int64]string) *string {
	switch entityType, id := entity(log); entityType {
	case "account":
		if person, ok := people[id]; ok {
			return &person.FullName
		}
	case "role":
		if label, ok := roleLabels[id]; ok {
			return &label
		}
	}
	return nil
}
