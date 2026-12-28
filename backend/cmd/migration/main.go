// Command migration writes a Goose migration with the difference between the existing migrations and ent/schema.
// Run it from the backend folder: go run ./cmd/migration <name>
//
// After editing a migration that isn't deployed yet, or writing one by hand, run it with -rehash to update atlas.sum.
//
// It replays the migrations on a database of its own, which it creates beside DATABASE_URL's and then drops.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	atlas "ariga.io/atlas/sql/migrate"
	"ariga.io/atlas/sql/sqltool"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	_ "github.com/jackc/pgx/v5/stdlib"

	"preludehealth/backend/ent/migrate"
	"preludehealth/backend/internal/platform/config"
)

const dir = "ent/migrate/migrations"

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./cmd/migration <name> | -rehash")
	}
	if os.Args[1] == "-rehash" {
		if err := rehash(); err != nil {
			log.Fatal(err)
		}
		return
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := run(context.Background(), cfg.DatabaseURL, os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, databaseURL, name string) (err error) {
	server, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}
	defer server.Close()

	scratch := "migration_diff_" + strings.ToLower(rand.Text())
	if _, err := server.ExecContext(ctx, "CREATE DATABASE "+scratch); err != nil {
		return fmt.Errorf("create scratch database: %w", err)
	}
	defer func() {
		_, dropErr := server.ExecContext(ctx, "DROP DATABASE "+scratch)
		err = errors.Join(err, dropErr)
	}()

	target, err := url.Parse(databaseURL)
	if err != nil {
		return err
	}
	target.Path = "/" + scratch
	db, err := sql.Open("pgx", target.String())
	if err != nil {
		return err
	}
	defer db.Close()

	migrations, err := sqltool.NewGooseDir(dir)
	if err != nil {
		return err
	}
	return migrate.NewSchema(entsql.OpenDB(dialect.Postgres, db)).NamedDiff(ctx, name,
		schema.WithDir(migrations),
		schema.WithMigrationMode(schema.ModeReplay),
		schema.WithDialect(dialect.Postgres),
		schema.WithDropColumn(true),
		schema.WithDropIndex(true),
	)
}

func rehash() error {
	migrations, err := sqltool.NewGooseDir(dir)
	if err != nil {
		return err
	}
	sum, err := migrations.Checksum()
	if err != nil {
		return err
	}
	return atlas.WriteSumFile(migrations, sum)
}
