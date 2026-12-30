// Package auditlogs shows who changed what.
package auditlogs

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
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/rbac"
)

type Feature struct {
	DB      *ent.Client
	Checker *rbac.Checker
}

func (f *Feature) Register(grp *huma.Group) {
	huma.Register(grp, huma.Operation{
		OperationID: "audit-logs-index",
		Method:      http.MethodGet,
		Path:        "/audit-logs",
		Summary:     "List recent append-only access logs",
		Tags:        []string{"Audit"},
	}, f.list)
}

const maxAuditLogs = 100

type AuditLogDTO struct {
	ID         uuid.UUID      `json:"id"`
	AccountID  *int64         `json:"account_id,omitempty"`
	ActorRole  *string        `json:"actor_role,omitempty" doc:"What the account was to the patient, such as main_doctor"`
	PatientID  *uuid.UUID     `json:"patient_id,omitempty"`
	EpisodeID  *uuid.UUID     `json:"episode_id,omitempty"`
	Action     string         `json:"action"`
	Result     string         `json:"result"`
	EntityType *string        `json:"entity_type,omitempty"`
	EntityID   *string        `json:"entity_id,omitempty"`
	Metadata   map[string]any `json:"metadata"`
	Actor      *PersonDTO     `json:"actor,omitempty" doc:"Who did it, while their account exists"`
	ActingFor  *PersonDTO     `json:"acting_for,omitempty" doc:"The absent department head whose lent permission they used"`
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

func (f *Feature) list(ctx context.Context, _ *struct{}) (*AuditLogsResponse, error) {
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.AuditLogsView); err != nil {
		return nil, huma.Error403Forbidden("Thiếu quyền: audit_logs.view")
	}
	rows, err := f.DB.AccessLog.Query().Order(ent.Desc(accesslog.FieldOccurredAt)).Limit(maxAuditLogs).All(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tải được nhật ký hoạt động. Hãy thử lại.")
	}
	resp := &AuditLogsResponse{}
	people, roleLabels, err := namesIn(ctx, f.DB, rows)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tải được nhật ký hoạt động. Hãy thử lại.")
	}
	resp.Body.Limit = maxAuditLogs
	resp.Body.Logs = make([]AuditLogDTO, 0, len(rows))
	for _, row := range rows {
		var actor, actingFor *PersonDTO
		if row.AccountID != nil {
			actor = people[*row.AccountID]
		}
		if row.ActingForID != nil {
			actingFor = people[*row.ActingForID]
		}
		resp.Body.Logs = append(resp.Body.Logs, AuditLogDTO{
			ID:         row.ID,
			AccountID:  row.AccountID,
			ActorRole:  row.ActorRole,
			PatientID:  row.PatientID,
			EpisodeID:  row.EpisodeID,
			Action:     row.Action,
			Result:     string(row.Result),
			EntityType: row.EntityType,
			EntityID:   row.EntityID,
			Metadata:   row.Metadata,
			OccurredAt: row.OccurredAt,
			Actor:      actor,
			ActingFor:  actingFor,
			Target:     targetName(row, people, roleLabels),
		})
	}
	return resp, nil
}

// namesIn loads the accounts and role labels that the logs mention, by ID.
func namesIn(ctx context.Context, client *ent.Client, logs []*ent.AccessLog) (map[int64]*PersonDTO, map[int64]string, error) {
	var accountIDs, roleIDs []int64
	for _, log := range logs {
		if log.AccountID != nil {
			accountIDs = append(accountIDs, *log.AccountID)
		}
		if log.ActingForID != nil {
			accountIDs = append(accountIDs, *log.ActingForID)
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
			people[a.ID] = &PersonDTO{ID: a.ID, FullName: auth.FullName(a), Email: a.Email}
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
