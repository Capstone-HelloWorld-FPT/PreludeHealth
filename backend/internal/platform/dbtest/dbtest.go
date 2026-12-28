// Package dbtest gives each test a PostgreSQL database of its own.
package dbtest

import (
	"context"
	"crypto/rand"
	"database/sql"

	"net/url"
	"os"
	"strings"
	"testing"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/migrate/migrations"
	"preludehealth/backend/internal/platform/db"
)

const defaultServer = "postgres://postgres@127.0.0.1:5432/postgres?sslmode=disable"

// New creates a database on TEST_DATABASE_URL's server, migrates it, and drops it when the test ends.
func New(t testing.TB) (*ent.Client, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	serverURL := os.Getenv("TEST_DATABASE_URL")
	if serverURL == "" {
		serverURL = defaultServer
	}

	server, err := sql.Open("pgx", serverURL)
	if err != nil {
		t.Fatal(err)
	}
	name := "prelude_test_" + strings.ToLower(rand.Text())
	if _, err := server.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test database (is PostgreSQL running? try `npm run up`): %v", err)
	}
	t.Cleanup(func() {
		if _, err := server.ExecContext(ctx, "DROP DATABASE "+name); err != nil {
			t.Errorf("drop test database: %v", err)
		}
		_ = server.Close()
	})

	target, err := url.Parse(serverURL)
	if err != nil {
		t.Fatal(err)
	}
	target.Path = "/" + name
	client, sqlDB, err := db.Open(ctx, target.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if err := migrations.Up(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	if err := db.SeedDefaultRole(ctx, client); err != nil {
		t.Fatal(err)
	}
	return client, sqlDB
}
