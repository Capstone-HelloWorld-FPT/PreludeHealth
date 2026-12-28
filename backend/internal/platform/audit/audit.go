package audit

import (
	"context"
	"fmt"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
)

type Entry struct {
	AccountID  *int64
	Action     string
	Result     accesslog.Result
	EntityType *string
	EntityID   *string
	Metadata   map[string]any
	OccurredAt time.Time
}

func By(accountID int64, action string) Entry {
	return Entry{
		AccountID:  &accountID,
		Action:     action,
		Result:     accesslog.ResultAllowed,
		Metadata:   map[string]any{},
		OccurredAt: time.Now(),
	}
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
	e.Metadata = map[string]any{"changed": fields}
	return e
}

func (e Entry) With(meta map[string]any) Entry {
	e.Metadata = meta
	return e
}

func (e Entry) Record(ctx context.Context, client *ent.Client) error {
	return client.AccessLog.Create().
		SetNillableAccountID(e.AccountID).
		SetAction(e.Action).
		SetResult(e.Result).
		SetNillableEntityType(e.EntityType).
		SetNillableEntityID(e.EntityID).
		SetMetadata(e.Metadata).
		SetOccurredAt(e.OccurredAt).
		Exec(ctx)
}
