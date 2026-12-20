package database_test

import (
	"context"
	"io/fs"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/khasherdene-b/relay/internal/platform/database"
	"github.com/khasherdene-b/relay/internal/platform/database/dbtest"
)

// Every migration must roll back cleanly and apply again.
func TestMigrationsRollBackAndReapply(t *testing.T) {
	pool := dbtest.New(t) // already migrated up
	ctx := context.Background()

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, database.Migrations())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	// Running Migrate on an up-to-date database is a no-op.
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationsAreEmbedded(t *testing.T) {
	names, _ := fs.Glob(database.Migrations(), "*.sql")
	if len(names) == 0 {
		t.Fatal("no migrations embedded")
	}
}
