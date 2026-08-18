package server

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	testv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1/testv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// gooseVersionTable is goose's bookkeeping table. Reset leaves it alone so
// the follow-up migration run is an idempotent no-op instead of a failing
// re-CREATE of tables that still exist.
const gooseVersionTable = "goose_db_version"

// testService implements setlist.test.v1.TestService (spec §9). It is
// registered on the mux only when APP_ENV=test. Reset lives here; Seed and
// its fixtures live in seed.go. The embedded handler keeps any future RPC
// answering Unimplemented instead of breaking the build.
type testService struct {
	testv1connect.UnimplementedTestServiceHandler

	pool    *pgxpool.Pool
	migrate func(ctx context.Context) error
	store   *store.Store
}

// Reset truncates every application table and re-runs migrations, returning
// the database to a pristine, fully migrated state.
func (s *testService) Reset(
	ctx context.Context,
	_ *connect.Request[testv1.ResetRequest],
) (*connect.Response[testv1.ResetResponse], error) {
	if s.pool == nil || s.migrate == nil {
		return nil, connect.NewError(
			connect.CodeFailedPrecondition,
			errors.New("test service has no database"),
		)
	}

	tables, err := s.listTables(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	if len(tables) > 0 {
		quoted := make([]string, 0, len(tables))
		for _, table := range tables {
			quoted = append(quoted, pgx.Identifier{table}.Sanitize())
		}
		stmt := "TRUNCATE TABLE " + strings.Join(quoted, ", ") + " RESTART IDENTITY CASCADE"
		if _, err := s.pool.Exec(ctx, stmt); err != nil {
			return nil, connect.NewError(
				connect.CodeInternal,
				fmt.Errorf("truncating tables: %w", err),
			)
		}
	}

	if err := s.migrate(ctx); err != nil {
		return nil, connect.NewError(
			connect.CodeInternal,
			fmt.Errorf("re-running migrations: %w", err),
		)
	}

	return connect.NewResponse(&testv1.ResetResponse{}), nil
}

// listTables returns every table in the public schema except goose's
// version table.
func (s *testService) listTables(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> $1`,
		gooseVersionTable,
	)
	if err != nil {
		return nil, fmt.Errorf("listing tables: %w", err)
	}
	defer rows.Close()

	tables := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scanning table name: %w", err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading tables: %w", err)
	}
	return tables, nil
}
