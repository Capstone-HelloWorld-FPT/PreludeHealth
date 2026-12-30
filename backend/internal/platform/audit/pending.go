package audit

import (
	"context"
	"log/slog"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/pendinglogentry"
)

type mayWaitKey struct{}

func MayWait(ctx context.Context) context.Context {
	return context.WithValue(ctx, mayWaitKey{}, true)
}

func mayWait(ctx context.Context) bool {
	isAllowed, _ := ctx.Value(mayWaitKey{}).(bool)
	return isAllowed
}

func (e Entry) writeOrQueue(ctx context.Context, client *ent.Client) error {
	if _, err := client.ExecContext(ctx, "SAVEPOINT log_entry"); err != nil {
		return err
	}
	writeErr := e.write(ctx, client)
	if writeErr == nil {
		_, err := client.ExecContext(ctx, "RELEASE SAVEPOINT log_entry")
		return err
	}
	if _, err := client.ExecContext(ctx, "ROLLBACK TO SAVEPOINT log_entry"); err != nil {
		return err
	}
	slog.ErrorContext(ctx, "the audit log is down, so an entry waits", "action", e.Action, "err", writeErr)
	return client.PendingLogEntry.Create().
		SetNillableAccountID(e.AccountID).
		SetNillableActingForID(e.ActingForID).
		SetNillableActorRole(e.ActorRole).
		SetAction(e.Action).
		SetResult(string(e.Result)).
		SetNillablePatientID(e.PatientID).
		SetNillableEpisodeID(e.EpisodeID).
		SetNillableEntityType(e.EntityType).
		SetNillableEntityID(e.EntityID).
		SetMetadata(e.Metadata).
		SetOccurredAt(e.OccurredAt).
		Exec(ctx)
}

func WriteOldestPending(ctx context.Context, client *ent.Client) (bool, error) {
	waiting, err := client.PendingLogEntry.Query().Order(ent.Asc(pendinglogentry.FieldID)).ForUpdate().First(ctx)
	if ent.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	entry := Entry{
		AccountID: waiting.AccountID, ActingForID: waiting.ActingForID, ActorRole: waiting.ActorRole, Action: waiting.Action,
		Result: accesslog.Result(waiting.Result), PatientID: waiting.PatientID, EpisodeID: waiting.EpisodeID,
		EntityType: waiting.EntityType, EntityID: waiting.EntityID, Metadata: waiting.Metadata, OccurredAt: waiting.OccurredAt,
	}
	if err := entry.write(ctx, client); err != nil {
		return false, err
	}
	return true, client.PendingLogEntry.DeleteOne(waiting).Exec(ctx)
}
