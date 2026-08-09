// Package db owns database connectivity and schema migrations. The app talks
// to Postgres through a pgx/v5 pool; goose gets a short-lived database/sql
// handle via the pgx stdlib adapter, because that is the interface goose
// speaks (recorded decision: pgxpool for the app, pgx stdlib for goose).
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	"github.com/mertdemirlicakmak/comic-set-tracker/migrations"
)

// NewPool opens a pgx connection pool and verifies connectivity with a ping.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}
	return pool, nil
}

// Migrate applies all pending migrations from the embedded FS. It is run on
// every server start and re-run by TestService.Reset; goose makes it a no-op
// when the schema is already current.
func Migrate(ctx context.Context, databaseURL string) (err error) {
	connCfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("parsing database url: %w", err)
	}

	sqlDB := sql.OpenDB(stdlib.GetConnector(*connCfg))
	defer func() {
		err = errors.Join(err, sqlDB.Close())
	}()

	provider, err := goose.NewProvider(database.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return fmt.Errorf("creating goose provider: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("running migrations: %w", err)
	}
	return nil
}
