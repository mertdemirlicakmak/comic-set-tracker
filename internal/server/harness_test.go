package server_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"buf.build/go/protovalidate"
	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1/testv1connect"
	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/config"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/db"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/dbtest"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/server"
)

const harnessToken = "harness-token"

// harnessNow is the instant every test starts from unless it says otherwise —
// an evening, because shows happen at night and a UTC-midnight fixture hides
// exactly the civil-date bugs spec §4.1 warns about.
var harnessNow = time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)

type harness struct {
	Pool *pgxpool.Pool
	URL  string
	HTTP *http.Client
	// Logs holds everything the server logged during the test. Only the
	// tests that assert on log output read it.
	Logs *syncBuffer

	Bits     setlistv1connect.BitServiceClient
	Setlists setlistv1connect.SetlistServiceClient
	Tags     setlistv1connect.TagServiceClient
	Venues   setlistv1connect.VenueServiceClient
	Shows    setlistv1connect.ShowServiceClient
	Test     testv1connect.TestServiceClient

	Now time.Time
}

// newHarness builds a server over a database of this test's own, in
// APP_ENV=test so the x-test-now header is honoured.
func newHarness(t *testing.T) *harness {
	t.Helper()

	pool, dsn := dbtest.NewDB(t)
	return newHarnessWith(t, pool, func(ctx context.Context) error {
		return db.Migrate(ctx, dsn)
	})
}

// newBareHarness builds a server with NO database, for the tests that only
// need routing, auth, validation, or the unimplemented surface. It touches no
// Docker, so it still runs under `make test-unit`.
func newBareHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWith(t, nil, nil)
}

func newHarnessWith(
	t *testing.T,
	pool *pgxpool.Pool,
	migrate func(context.Context) error,
) *harness {
	t.Helper()

	logs := &syncBuffer{}
	handler := server.New(server.Options{
		Config: &config.Config{
			AppEnv:      config.EnvTest,
			DatabaseURL: "unused-by-the-handler",
			AuthToken:   harnessToken,
			Port:        "8080",
		},
		Logger:  slog.New(slog.NewJSONHandler(logs, nil)),
		Pool:    pool,
		Migrate: migrate,
	})

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	httpClient := &http.Client{
		Transport: &harnessTransport{base: srv.Client().Transport},
	}
	opts := connect.WithClientOptions(
		connect.WithInterceptors(testNowInterceptor(), responseValidator()),
	)

	return &harness{
		Pool:     pool,
		URL:      srv.URL,
		HTTP:     httpClient,
		Logs:     logs,
		Bits:     setlistv1connect.NewBitServiceClient(httpClient, srv.URL, opts),
		Setlists: setlistv1connect.NewSetlistServiceClient(httpClient, srv.URL, opts),
		Tags:     setlistv1connect.NewTagServiceClient(httpClient, srv.URL, opts),
		Venues:   setlistv1connect.NewVenueServiceClient(httpClient, srv.URL, opts),
		Shows:    setlistv1connect.NewShowServiceClient(httpClient, srv.URL, opts),
		Test:     testv1connect.NewTestServiceClient(httpClient, srv.URL, opts),
		Now:      harnessNow,
	}
}

// syncBuffer collects log output. The server logs from whichever goroutine is
// serving, and the concurrency tests fire eight at once, so the writes need a
// lock or -race reports them.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// harnessTransport attaches the bearer token to every request.
type harnessTransport struct{ base http.RoundTripper }

func (t *harnessTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+harnessToken)
	return t.base.RoundTrip(req)
}

type testNowKey struct{}

// Ctx is a request context pinned to the harness's default instant.
func (h *harness) Ctx(t *testing.T) context.Context { return h.At(t, h.Now) }

// At is a request context pinned to ts.
//
// It is FATAL on a sub-second instant rather than truncating: the x-test-now
// header is RFC3339, so a fractional second is silently dropped on the wire.
// TestArchiveBit_Idempotent is built on "advance the clock so a re-stamp would
// be visible" — with a sub-second advance and silent truncation it would
// assert nothing and pass against a server that re-stamps.
func (h *harness) At(t *testing.T, ts time.Time) context.Context {
	t.Helper()
	if !ts.Equal(ts.Truncate(time.Second)) {
		t.Fatalf("harness clock %s has sub-second precision, which x-test-now cannot carry", ts)
	}
	return context.WithValue(t.Context(), testNowKey{}, ts)
}

// testNowInterceptor drives the server clock through the x-test-now header
// (spec §9) rather than by injecting a Clock directly. It exercises the exact
// mechanism the E2E repo will use, on every request of every test, instead of
// in one dedicated test.
func testNowInterceptor() connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if ts, ok := ctx.Value(testNowKey{}).(time.Time); ok {
				req.Header().Set("x-test-now", ts.UTC().Format(time.RFC3339))
			}
			return next(ctx, req)
		}
	}
}

// responseValidator runs protovalidate over every response in the suite.
//
// server.New builds validate.NewInterceptor() with no options, so nothing in
// production checks Bit.status != 0, that Bit.current_version_id is a UUID, or
// that DiffHunk.from_start_line >= 1. Enabling response validation on the
// server would make the environment the E2E repo runs against behave
// differently from the shipped image; doing it here covers every response with
// zero production divergence.
//
// It validates responses ONLY. The server must remain the thing that rejects
// bad requests, because that is what the Python repo depends on. It returns a
// plain error rather than a *connect.Error, so connect.CodeOf reports Unknown
// and no wantCode assertion can mistake it for a plausible failure.
func responseValidator() connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			resp, err := next(ctx, req)
			if err != nil || resp == nil {
				return resp, err
			}
			msg, ok := resp.Any().(proto.Message)
			if !ok {
				return resp, nil
			}
			if vErr := protovalidate.Validate(msg); vErr != nil {
				return nil, fmt.Errorf("%s response failed protovalidate: %w",
					req.Spec().Procedure, vErr)
			}
			return resp, nil
		}
	}
}

// wantCode asserts the Connect code and, when field is non-empty, that a
// setlist.v1.ErrorDetail carrying that field path rode along.
//
// LOUDLY: only handler-raised errors carry setlist.v1.ErrorDetail.
// protovalidate failures carry buf.validate.Violations instead — pass an empty
// field for those.
func wantCode(t *testing.T, err error, code connect.Code, field string) {
	t.Helper()

	if err == nil {
		t.Fatalf("call succeeded, want %v", code)
	}
	if got := connect.CodeOf(err); got != code {
		t.Fatalf("code = %v, want %v (error: %v)", got, code, err)
	}
	if field == "" {
		return
	}

	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		t.Fatalf("error is not a *connect.Error: %v", err)
	}
	for _, detail := range connectErr.Details() {
		msg, valueErr := detail.Value()
		if valueErr != nil {
			continue
		}
		if errDetail, ok := msg.(*setlistv1.ErrorDetail); ok && errDetail.GetField() == field {
			return
		}
	}
	t.Fatalf("no setlist.v1.ErrorDetail with field %q on %v", field, err)
}
