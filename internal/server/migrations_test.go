package server_test

import (
	"context"
	"database/sql"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	testv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1"
	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"

	"github.com/mertdemirlicakmak/comic-set-tracker/internal/dbtest"
	"github.com/mertdemirlicakmak/comic-set-tracker/migrations"
)

// The tables 0001 creates. A migration that adds one updates this list.
var schemaTables = []string{
	"bit_tags", "bit_versions", "bits", "performances",
	"setlist_items", "setlists", "shows", "tags", "venues",
}

// TestMigrationsDownUp exercises the rollback half of every migration, which
// nothing else runs — `db.Migrate` only ever goes up, and a Down that silently
// does nothing looks identical to one that works.
//
// The provider is built here rather than in internal/db because the server has
// no legitimate reason to expose a way down.
func TestMigrationsDownUp(t *testing.T) {
	t.Parallel()

	_, dsn := dbtest.NewDB(t)
	ctx := t.Context()

	connCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parsing dsn: %v", err)
	}
	sqlDB := sql.OpenDB(stdlib.GetConnector(*connCfg))
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Logf("closing migration handle: %v", err)
		}
	})

	provider, err := goose.NewProvider(database.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatalf("creating goose provider: %v", err)
	}

	if got := countSchemaTables(ctx, t, sqlDB); got != len(schemaTables) {
		t.Fatalf("fixture starts with %d tables, want %d", got, len(schemaTables))
	}

	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("migrating down: %v", err)
	}
	// Without this assertion a Down that dropped nothing would pass: the Up
	// that follows is a no-op when the tables never went away.
	if got := countSchemaTables(ctx, t, sqlDB); got != 0 {
		t.Errorf("after DownTo(0) there are %d application tables, want 0", got)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrating back up: %v", err)
	}
	if got := countSchemaTables(ctx, t, sqlDB); got != len(schemaTables) {
		t.Errorf("after Up there are %d application tables, want %d", got, len(schemaTables))
	}
}

// TestTestServiceReset covers the RPC milestone 0 shipped untested: it must
// leave the database empty AND fully migrated, not merely empty.
func TestTestServiceReset(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.createTag(t, "survives-nothing")

	if _, err := h.Test.Reset(h.Ctx(t), connect.NewRequest(&testv1.ResetRequest{})); err != nil {
		t.Fatalf("Reset: %v", err)
	}

	tags, err := h.Tags.ListTags(h.Ctx(t), connect.NewRequest(&setlistv1.ListTagsRequest{}))
	if err != nil {
		t.Fatalf("ListTags after Reset: %v", err)
	}
	if got := len(tags.Msg.GetTags()); got != 0 {
		t.Errorf("tags after Reset = %d, want 0", got)
	}

	// The schema must still be there: Reset truncates and re-migrates.
	if _, err := h.Tags.CreateTag(h.Ctx(t), connect.NewRequest(&setlistv1.CreateTagRequest{
		Name: "after reset",
	})); err != nil {
		t.Errorf("CreateTag after Reset: %v — the schema did not survive", err)
	}
}

func countSchemaTables(ctx context.Context, t *testing.T, sqlDB *sql.DB) int {
	t.Helper()

	var count int
	err := sqlDB.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_tables
		WHERE schemaname = 'public' AND tablename <> 'goose_db_version'`,
	).Scan(&count)
	if err != nil {
		t.Fatalf("counting tables: %v", err)
	}
	return count
}
