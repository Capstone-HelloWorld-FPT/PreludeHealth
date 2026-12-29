package care

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clientrequest"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rest"
)

// Once runs work in a transaction and remembers the ID it made under the key the client chose. Sending the same key
// again returns that ID without running work. When work fails, the key stays free.
func (c *Clinic) Once(
	ctx context.Context, accountID int64, key uuid.UUID, action string, work func(db *ent.Client) (uuid.UUID, error),
) (uuid.UUID, error) {
	return db.WithTxValue(ctx, c.DB, func(tx *ent.Tx) (uuid.UUID, error) {
		// A second request with the same key waits here until the first one commits or rolls back.
		claimed, err := tx.ExecContext(ctx, `
			INSERT INTO client_requests (account_id, client_key, action, created_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT DO NOTHING`, accountID, key, action, c.Now())
		if err != nil {
			return uuid.Nil, err
		}
		isMine := clientrequest.And(clientrequest.AccountIDEQ(accountID), clientrequest.ClientKeyEQ(key))
		if rows, err := claimed.RowsAffected(); err != nil {
			return uuid.Nil, err
		} else if rows == 0 {
			earlier, err := tx.ClientRequest.Query().Where(isMine).Only(ctx)
			if err != nil {
				return uuid.Nil, err
			}
			if earlier.Action != action || earlier.OutcomeID == nil {
				return uuid.Nil, ErrKeyReused()
			}
			return *earlier.OutcomeID, nil
		}

		id, err := work(tx.Client())
		if err != nil {
			return uuid.Nil, err
		}
		return id, tx.ClientRequest.Update().Where(isMine).SetOutcomeID(id).Exec(ctx)
	})
}

func ErrKeyReused() error {
	return rest.Refuse("client_key_reused", "Khóa yêu cầu này đã được dùng cho một thao tác khác.")
}

// Replayed returns what Once already made under this key. Ask it before refusing an action that ends the caller's own
// access, or sending the same request again is refused although it was stored.
func (c *Clinic) Replayed(ctx context.Context, accountID int64, key uuid.UUID, action string) (uuid.UUID, bool, error) {
	earlier, err := c.DB.ClientRequest.Query().
		Where(clientrequest.AccountIDEQ(accountID), clientrequest.ClientKeyEQ(key)).Only(ctx)
	if ent.IsNotFound(err) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	if earlier.Action != action || earlier.OutcomeID == nil {
		return uuid.Nil, false, ErrKeyReused()
	}
	return *earlier.OutcomeID, true, nil
}

// InTx runs work in a transaction.
func (c *Clinic) InTx(ctx context.Context, work func(db *ent.Client) error) error {
	return db.WithTx(ctx, c.DB, func(tx *ent.Tx) error { return work(tx.Client()) })
}
