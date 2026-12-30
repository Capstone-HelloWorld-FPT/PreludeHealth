// Package audit writes the append-only log of who did what.
package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/internal/platform/rbac"
)

// Entry never holds the values that changed, only the names of the fields.
type Entry struct {
	AccountID   *int64
	ActingForID *int64
	// ActorRole is what the account was to the patient, such as main_doctor.
	ActorRole  *string
	Action     string
	Result     accesslog.Result
	PatientID  *uuid.UUID
	EpisodeID  *uuid.UUID
	EntityType *string
	EntityID   *string
	Metadata   map[string]any
	OccurredAt time.Time
}

func By(accountID int64, action string) Entry {
	e := BySystem(action)
	e.AccountID = &accountID
	return e
}

// BySystem is something no account did, such as a scheduled task.
func BySystem(action string) Entry {
	return Entry{Action: action, Result: accesslog.ResultAllowed, Metadata: map[string]any{}, OccurredAt: time.Now()}
}

func (e Entry) Denied() Entry {
	e.Result = accesslog.ResultDenied
	return e
}

func (e Entry) On(entityType string, id any) Entry {
	sid := fmt.Sprint(id)
	e.EntityType = &entityType
	e.EntityID = &sid
	return e
}

func (e Entry) Changed(fields ...string) Entry {
	e.Metadata = map[string]any{"changed": append([]string{}, fields...)}
	return e
}

func (e Entry) With(meta map[string]any) Entry {
	e.Metadata = meta
	return e
}

func (e Entry) Record(ctx context.Context, client *ent.Client) error {
	if e.AccountID != nil && e.Result == accesslog.ResultAllowed {
		e.ActingForID = rbac.ActingFor(ctx, *e.AccountID)
	}
	if mayWait(ctx) {
		return e.writeOrQueue(ctx, client)
	}
	return e.write(ctx, client)
}

func (e Entry) write(ctx context.Context, client *ent.Client) error {
	return client.AccessLog.Create().
		SetNillableActingForID(e.ActingForID).
		SetNillableAccountID(e.AccountID).
		SetNillableActorRole(e.ActorRole).
		SetAction(e.Action).
		SetResult(e.Result).
		SetNillablePatientID(e.PatientID).
		SetNillableEpisodeID(e.EpisodeID).
		SetNillableEntityType(e.EntityType).
		SetNillableEntityID(e.EntityID).
		SetMetadata(e.Metadata).
		SetOccurredAt(e.OccurredAt).
		Exec(ctx)
}
