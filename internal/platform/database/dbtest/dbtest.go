// Package dbtest gives each test its own freshly migrated PostgreSQL database.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/khasherdene-b/relay/internal/platform/database"
)

// New creates relay_test_<random>, migrates it and drops it when the test
// ends. It skips the test when RELAY_TEST_DATABASE_URL is not set.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	admin := os.Getenv("RELAY_TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("RELAY_TEST_DATABASE_URL not set: run `make up` and use `make test`")
	}
	ctx := context.Background()

	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	name := "relay_test_" + hex.EncodeToString(buf)

	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatalf("testdb: connect: %v", err)
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("testdb: create: %v", err)
	}
	conn.Close(ctx)

	u, err := url.Parse(admin)
	if err != nil {
		t.Fatalf("testdb: parse url: %v", err)
	}
	u.Path = "/" + name
	pool, err := database.Open(ctx, u.String())
	if err != nil {
		t.Fatalf("testdb: open: %v", err)
	}
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatalf("testdb: migrate: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		c, err := pgx.Connect(ctx, admin)
		if err != nil {
			t.Errorf("testdb: cleanup connect: %v", err)
			return
		}
		defer c.Close(ctx)
		if _, err := c.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("testdb: drop: %v", err)
		}
	})
	return pool
}
