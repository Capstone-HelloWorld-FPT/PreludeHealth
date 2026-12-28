package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	_ "github.com/jackc/pgx/v5/stdlib"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/role"
	"preludehealth/backend/internal/platform/rbac"
)

func Open(ctx context.Context, databaseURL string) (*ent.Client, *sql.DB, error) {
	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("db: open: %w", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("db: ping: %w", err)
	}

	return ent.NewClient(ent.Driver(entsql.OpenDB("postgres", sqlDB))), sqlDB, nil
}

func WithTx(ctx context.Context, client *ent.Client, fn func(tx *ent.Tx) error) error {
	tx, err := client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if v := recover(); v != nil {
			_ = tx.Rollback()
			panic(v)
		}
	}()
	if err := fn(tx); err != nil {
		if rerr := tx.Rollback(); rerr != nil {
			return fmt.Errorf("%w (rollback failed: %v)", err, rerr)
		}
		return err
	}
	return tx.Commit()
}

func WithTxValue[T any](ctx context.Context, client *ent.Client, fn func(tx *ent.Tx) (T, error)) (T, error) {
	var zero T
	tx, err := client.Tx(ctx)
	if err != nil {
		return zero, err
	}
	defer func() {
		if v := recover(); v != nil {
			_ = tx.Rollback()
			panic(v)
		}
	}()
	val, err := fn(tx)
	if err != nil {
		if rerr := tx.Rollback(); rerr != nil {
			return zero, fmt.Errorf("%w (rollback failed: %v)", err, rerr)
		}
		return zero, err
	}
	if err := tx.Commit(); err != nil {
		return zero, err
	}
	return val, nil
}

// SeedDefaultRole ensures the implicit "account" role exists.
func SeedDefaultRole(ctx context.Context, client *ent.Client) error {
	exists, err := client.Role.Query().Where(role.NameEQ(rbac.RoleDefault)).Exist(ctx)
	if err != nil || exists {
		return err
	}
	return client.Role.Create().
		SetName(rbac.RoleDefault).
		SetLabel("Account").
		SetWeight(0).
		Exec(ctx)
}
