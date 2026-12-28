package migrations_test

import (
	"bytes"
	"context"
	"testing"

	atlas "ariga.io/atlas/sql/migrate"
	"ariga.io/atlas/sql/sqltool"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"

	"preludehealth/backend/ent/migrate"
	"preludehealth/backend/internal/platform/dbtest"
)

func TestMigrationsMatchTheirChecksums(t *testing.T) {
	dir, err := sqltool.NewGooseDir(".")
	if err != nil {
		t.Fatal(err)
	}
	if err := atlas.Validate(dir); err != nil {
		t.Fatalf("%v: a migration was changed; see cmd/migration", err)
	}
}

func TestMigrationsCreateTheEntSchema(t *testing.T) {
	_, db := dbtest.New(t)
	var missing bytes.Buffer
	err := migrate.NewSchema(entsql.OpenDB(dialect.Postgres, db)).
		WriteTo(context.Background(), &missing, schema.WithDropColumn(true), schema.WithDropIndex(true))
	if err != nil {
		t.Fatal(err)
	}
	if sql := bytes.TrimSpace(missing.Bytes()); len(sql) > 0 && !bytes.Equal(sql, []byte("BEGIN;\nCOMMIT;")) {
		t.Errorf("ent/schema has changes without a migration; run go run ./cmd/migration <name>:\n%s", sql)
	}
}
