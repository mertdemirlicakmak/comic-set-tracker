// Package dbtest is the Postgres fixture for database-backed tests: one
// container per test binary, one migrated template database, cloned per test.
//
// Per-test databases rather than per-test transactions, because the handlers
// call pool.Begin themselves. Rolling a test back would mean substituting a
// pgx.Tx for the pool everywhere, turning every handler transaction into a
// SAVEPOINT, making the concurrent-CreateBitVersion test impossible (two
// concurrent transactions cannot share one connection), and ruling out driving
// tests through the real httptest server. A clone costs tens of milliseconds
// and can never leak state.
package dbtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/mertdemirlicakmak/comic-set-tracker/internal/db"
)

const (
	// The image docker-compose.yml pins. The test database must be the
	// database that ships, not a lookalike: collation drives tag
	// case-folding (spec §4.1) and -alpine is a different libc.
	image = "postgres:16"

	dbUser     = "setlist"
	dbPassword = "setlist"
	dbBase     = "setlist"

	// Enough for one test's own pool plus the admin pool while
	// GOMAXPROCS tests run in parallel. Not 4: the concurrent
	// CreateBitVersion test fires eight requests at once, and a handler that
	// reads on the pool while holding a transaction would deadlock on a
	// smaller pool — a failure that reads like a handler bug.
	maxConnsPerTest = 10

	startupTimeout  = 3 * time.Minute
	adminTimeout    = 30 * time.Second
	drainTimeout    = 30 * time.Second
	cleanupTimeout  = 30 * time.Second
	drainPollPeriod = 25 * time.Millisecond
)

// Env is the running fixture: an admin connection plus the migrated template
// every test database is cloned from.
type Env struct {
	admin        *pgxpool.Pool
	baseDSN      string
	templateName string
	container    *postgres.PostgresContainer // nil when TEST_DATABASE_URL was used
}

var start = sync.OnceValues(startEnv)

// Start boots the fixture at most once per test binary, lazily, so a run that
// touches no database never talks to Docker. TEST_DATABASE_URL, when set, is
// used instead of starting a container.
func Start() (*Env, error) { return start() }

// Shutdown terminates the container. Called from TestMain, never from a test.
func Shutdown() {
	env, err := start()
	if err != nil || env == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()

	if env.admin != nil {
		env.admin.Close()
	}
	if env.container != nil {
		_ = testcontainers.TerminateContainer(env.container)
		return
	}
	// Borrowed database: the template is ours to clean up, the server is not.
	pool, err := pgxpool.New(ctx, env.baseDSN)
	if err != nil {
		return
	}
	defer pool.Close()
	_, _ = pool.Exec(ctx, `DROP DATABASE IF EXISTS `+quoteIdent(env.templateName))
}

func startEnv() (*Env, error) {
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	env := &Env{}

	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		env.baseDSN = dsn
	} else {
		ctr, err := postgres.Run(ctx, image,
			postgres.WithDatabase(dbBase),
			postgres.WithUsername(dbUser),
			postgres.WithPassword(dbPassword),
			// Durability is worthless here and costs most of the wall clock.
			// max_connections is raised because every parallel test holds its
			// own pool.
			testcontainers.WithCmdArgs(
				"-c", "full_page_writes=off",
				"-c", "synchronous_commit=off",
				"-c", "max_connections=200",
			),
			postgres.BasicWaitStrategies(),
		)
		if err != nil {
			// TerminateContainer is nil-safe; a partially-started container
			// must not outlive the failure that produced it.
			_ = testcontainers.TerminateContainer(ctr)
			return nil, fmt.Errorf("starting %s: %w", image, err)
		}
		dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			_ = testcontainers.TerminateContainer(ctr)
			return nil, fmt.Errorf("reading connection string: %w", err)
		}
		env.container, env.baseDSN = ctr, dsn
	}

	admin, err := pgxpool.New(ctx, env.baseDSN)
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", dbBase, err)
	}
	if err := admin.Ping(ctx); err != nil {
		admin.Close()
		return nil, fmt.Errorf("pinging %s: %w", dbBase, err)
	}
	env.admin = admin

	if err := env.buildTemplate(ctx); err != nil {
		admin.Close()
		return nil, err
	}
	return env, nil
}

// runID distinguishes this process's databases from those of any other suite
// sharing a TEST_DATABASE_URL.
var runID = uuid.New().String()[:8]

var dbSeq atomic.Uint64

// buildTemplate creates a database, migrates it, and drains it so it can serve
// as a CREATE DATABASE template.
func (e *Env) buildTemplate(ctx context.Context) error {
	e.templateName = "tmpl_" + runID

	if _, err := e.admin.Exec(ctx, `CREATE DATABASE `+quoteIdent(e.templateName)); err != nil {
		return fmt.Errorf("creating template database: %w", err)
	}

	// The real migrations, through the same code path the server runs at
	// startup — a fixture built by any other means can drift from production.
	if err := db.Migrate(ctx, e.dsnFor(e.templateName)); err != nil {
		return fmt.Errorf("migrating template database: %w", err)
	}

	return e.drain(ctx, e.templateName)
}

// drain makes name safe to use as a CREATE DATABASE template. Postgres refuses
// to clone a database that has any other session connected, and
// pg_terminate_backend only *signals* — so connections are barred, backends
// are killed, and then the count is polled to zero. Without the poll,
// "source database is being accessed by other users" shows up about one run in
// twenty.
func (e *Env) drain(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, drainTimeout)
	defer cancel()

	if _, err := e.admin.Exec(ctx,
		`ALTER DATABASE `+quoteIdent(name)+` WITH ALLOW_CONNECTIONS false`,
	); err != nil {
		return fmt.Errorf("barring connections to %s: %w", name, err)
	}

	for {
		var remaining int
		err := e.admin.QueryRow(ctx, `
			SELECT count(pg_terminate_backend(pid))
			FROM pg_stat_activity
			WHERE datname = $1 AND pid <> pg_backend_pid()`,
			name,
		).Scan(&remaining)
		if err != nil {
			return fmt.Errorf("draining %s: %w", name, err)
		}
		if remaining == 0 {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("draining %s: %d connections still open: %w",
				name, remaining, ctx.Err())
		case <-time.After(drainPollPeriod):
		}
	}
}

// dsnFor rewrites the base DSN to point at a different database on the same
// server.
func (e *Env) dsnFor(name string) string {
	u, err := url.Parse(e.baseDSN)
	if err != nil {
		// baseDSN came from the container or from the environment and was
		// already dialed successfully; an unparseable one is a programming
		// error, not a condition to handle.
		panic("dbtest: unparseable base DSN: " + err.Error())
	}
	u.Path = "/" + name
	return u.String()
}

// NewDB clones the migrated template and returns a pool scoped to a database
// of this test's own, dropped in t.Cleanup — unless SETLIST_KEEP_TEST_DB is
// set, which leaves it behind and logs its name so it can be inspected.
//
// SETLIST_NO_DOCKER=1 skips the test, and is refused when CI is set: a green CI
// build that skipped the whole integration suite has proved nothing.
func NewDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()

	if os.Getenv("SETLIST_NO_DOCKER") == "1" {
		if os.Getenv("CI") != "" {
			t.Fatal("SETLIST_NO_DOCKER is set under CI: the integration suite " +
				"must run there, not be skipped")
		}
		t.Skip("SETLIST_NO_DOCKER=1: skipping database-backed test")
	}

	env, err := Start()
	if err != nil {
		t.Fatalf("starting the Postgres fixture: %v\n\n"+
			"This test needs a running Docker daemon. Either start one, or run\n"+
			"    make test-unit\n"+
			"to skip every database-backed test, or point the suite at an\n"+
			"existing server with\n"+
			"    TEST_DATABASE_URL=postgres://user:pass@host:port/db?sslmode=disable",
			err)
	}

	name := fmt.Sprintf("t_%s_%d", runID, dbSeq.Add(1))

	ctx, cancel := context.WithTimeout(t.Context(), adminTimeout)
	defer cancel()
	if _, err := env.admin.Exec(ctx,
		`CREATE DATABASE `+quoteIdent(name)+` TEMPLATE `+quoteIdent(env.templateName),
	); err != nil {
		t.Fatalf("cloning template into %s: %v", name, err)
	}

	dsn := env.dsnFor(name)
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parsing %s DSN: %v", name, err)
	}
	cfg.MaxConns = maxConnsPerTest

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connecting to %s: %v", name, err)
	}

	t.Cleanup(func() {
		pool.Close()

		if os.Getenv("SETLIST_KEEP_TEST_DB") != "" {
			t.Logf("SETLIST_KEEP_TEST_DB set: leaving database %q at %s", name, dsn)
			return
		}
		// t.Context() is cancelled before cleanups run, so this builds its
		// own or the DROP never reaches the server.
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, err := env.admin.Exec(ctx,
			`DROP DATABASE IF EXISTS `+quoteIdent(name)+` WITH (FORCE)`,
		); err != nil {
			t.Logf("dropping test database %q: %v", name, err)
		}
	})

	return pool, dsn
}

// quoteIdent quotes a SQL identifier. Every name this package builds is
// assembled from a UUID and a counter, so this is belt-and-braces rather than
// a defence — but a database name reaching Exec unquoted is exactly the habit
// that eventually meets user input.
func quoteIdent(name string) string {
	return pgx.Identifier{name}.Sanitize()
}
