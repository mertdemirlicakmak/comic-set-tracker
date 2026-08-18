// Package server assembles the HTTP surface: the Connect mux with all v1
// services, the plain health endpoints, the embedded SPA fallback, and the
// single middleware chain wrapping all of it.
package server

import (
	"context"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"connectrpc.com/validate"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1/testv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/config"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/rpc"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/webui"
)

// Options carries the server's dependencies.
type Options struct {
	Config *config.Config
	Logger *slog.Logger
	// Pool backs /readyz and TestService.Reset. May be nil in unit tests, in
	// which case /readyz reports unavailable.
	Pool *pgxpool.Pool
	// Migrate re-runs the schema migrations; used by TestService.Reset.
	Migrate func(ctx context.Context) error
}

// New builds the complete HTTP handler: every setlist.v1 service (validated by
// the protovalidate interceptor), the PDF export, health probes, SPA fallback,
// all wrapped by the middleware chain.
func New(opts Options) http.Handler {
	interceptors := connect.WithInterceptors(
		// Outermost: connect's chain reverses the slice, so this sees every
		// error, protovalidate's included.
		errorLogInterceptor(opts.Logger),
		validate.NewInterceptor(),
	)

	// The built services need the database. Without a pool — the unit tests
	// that exercise routing, auth, the clock and validation only — they stay
	// Unimplemented rather than panicking on a nil pool. Unreachable in
	// production: cmd/server exits when db.NewPool fails.
	var (
		bitSvc     setlistv1connect.BitServiceHandler     = setlistv1connect.UnimplementedBitServiceHandler{}
		tagSvc     setlistv1connect.TagServiceHandler     = setlistv1connect.UnimplementedTagServiceHandler{}
		setlistSvc setlistv1connect.SetlistServiceHandler = setlistv1connect.UnimplementedSetlistServiceHandler{}
		venueSvc   setlistv1connect.VenueServiceHandler   = setlistv1connect.UnimplementedVenueServiceHandler{}
		showSvc    setlistv1connect.ShowServiceHandler    = setlistv1connect.UnimplementedShowServiceHandler{}
		// Plain HTTP, so there is no Unimplemented twin to fall back on: nil
		// means the route answers 503 (see exportHandler below).
		exportSvc http.Handler
	)
	// Declared outside the if: TestService.Seed shares the store, and stays
	// FailedPrecondition rather than panicking when there is no pool.
	var st *store.Store
	if opts.Pool != nil {
		st = store.NewStore(opts.Pool)
		bitSvc, tagSvc = rpc.NewBitService(st), rpc.NewTagService(st)
		setlistSvc = rpc.NewSetlistService(st)
		venueSvc, showSvc = rpc.NewVenueService(st), rpc.NewShowService(st)
		exportSvc = rpc.NewExportHandler(st)
	} else {
		opts.Logger.Warn("no database pool: every service and the PDF export are unimplemented")
	}

	mux := http.NewServeMux()
	mux.Handle(setlistv1connect.NewBitServiceHandler(bitSvc, interceptors))
	mux.Handle(setlistv1connect.NewSetlistServiceHandler(setlistSvc, interceptors))
	mux.Handle(setlistv1connect.NewTagServiceHandler(tagSvc, interceptors))
	mux.Handle(setlistv1connect.NewVenueServiceHandler(venueSvc, interceptors))
	mux.Handle(setlistv1connect.NewShowServiceHandler(showSvc, interceptors))

	// Test-only surface (spec §9): registered only when APP_ENV=test.
	if opts.Config.AppEnv == config.EnvTest {
		mux.Handle(testv1connect.NewTestServiceHandler(
			&testService{pool: opts.Pool, migrate: opts.Migrate, store: st},
			interceptors,
		))
	}

	// Plain HTTP on purpose (spec §6.3) — probes need no special client, and a
	// binary download over RPC buys nothing.
	mux.Handle("GET /healthz", healthzHandler())
	mux.Handle("GET /readyz", readyzHandler(opts.Pool))
	// More specific than the "/" SPA fallback below, so ServeMux prefers it.
	//
	// The pattern is {file}, not {id}.pdf, because a ServeMux wildcard must be
	// a WHOLE path segment — "{id}.pdf" is not a pattern, it panics at
	// registration. The spec fixes the URL as /export/setlist/{id}.pdf (§6.3),
	// so the handler splits the extension off itself.
	mux.Handle("GET /export/setlist/{file}", exportHandler(exportSvc))
	// Everything else under /export is a 404, NOT the SPA. Without this a
	// mistyped export URL — or a client built against a newer route than the
	// server it is talking to — gets index.html with a 200, which a browser
	// happily saves as a .pdf that will not open. The more specific pattern
	// above still wins for the real route.
	mux.HandleFunc("GET "+exportPrefix, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})

	// Everything else is the SPA: existing assets served as-is, unknown GET
	// paths fall back to index.html.
	mux.Handle("/", webui.Handler())

	return chain(opts.Config, opts.Logger, mux)
}

// exportHandler guards the PDF route against a nil service, which is the
// no-database case. It mirrors what /readyz reports rather than 404ing: the
// route exists, the database behind it does not.
func exportHandler(h http.Handler) http.Handler {
	if h != nil {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "database not configured", http.StatusServiceUnavailable)
	})
}
