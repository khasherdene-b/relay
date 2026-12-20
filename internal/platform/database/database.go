// Package database opens the PostgreSQL pool and applies migrations with goose.
// Queries live in queries/*.sql; `go tool sqlc generate` turns them into the
// type-safe dbgen package.
package database

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var embedded embed.FS

// Open connects, pings and returns a pool.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("db: parse url: %w", err)
	}
	cfg.ConnConfig.Tracer = otelpgx.NewTracer() // a span per query, when tracing is on
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return pool, nil
}

// Migrations is the embedded migration tree (for goose and for tests).
func Migrations() fs.FS {
	sub, err := fs.Sub(embedded, "migrations")
	if err != nil {
		panic(err) // the embed pattern guarantees the directory exists
	}
	return sub
}

// Migrate applies pending up-migrations. In deployments `relayctl migrate up`
// runs it once before the services start; tests call it directly. A Postgres
// session lock makes concurrent runs safe.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	provider, closeDB, err := NewMigrator(pool)
	if err != nil {
		return err
	}
	defer closeDB()
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("db: migrate up: %w", err)
	}
	return nil
}

// NewMigrator returns a goose provider over the embedded migrations, for
// relayctl's up, down and status. Call closeDB when done.
func NewMigrator(pool *pgxpool.Pool) (provider *goose.Provider, closeDB func(), err error) {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, nil, fmt.Errorf("db: migration lock: %w", err)
	}
	sqlDB := stdlib.OpenDBFromPool(pool)
	provider, err = goose.NewProvider(goose.DialectPostgres, sqlDB, Migrations(),
		goose.WithSessionLocker(locker))
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("db: goose: %w", err)
	}
	return provider, func() { _ = sqlDB.Close() }, nil
}
