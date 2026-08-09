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

// New builds the complete HTTP handler: Connect services (validated by the
// protovalidate interceptor, stubbed as Unimplemented for milestone 0),
// health probes, SPA fallback, all wrapped by the middleware chain.
func New(opts Options) http.Handler {
	interceptors := connect.WithInterceptors(validate.NewInterceptor())

	mux := http.NewServeMux()
	mux.Handle(setlistv1connect.NewBitServiceHandler(&bitService{}, interceptors))
	mux.Handle(setlistv1connect.NewSetlistServiceHandler(&setlistService{}, interceptors))
	mux.Handle(setlistv1connect.NewTagServiceHandler(&tagService{}, interceptors))
	mux.Handle(setlistv1connect.NewVenueServiceHandler(&venueService{}, interceptors))
	mux.Handle(setlistv1connect.NewShowServiceHandler(&showService{}, interceptors))

	// Test-only surface (spec §9): registered only when APP_ENV=test.
	if opts.Config.AppEnv == config.EnvTest {
		mux.Handle(testv1connect.NewTestServiceHandler(
			&testService{pool: opts.Pool, migrate: opts.Migrate},
			interceptors,
		))
	}

	// Plain HTTP on purpose (spec §6.3) — probes need no special client.
	mux.Handle("GET /healthz", healthzHandler())
	mux.Handle("GET /readyz", readyzHandler(opts.Pool))

	// Everything else is the SPA: existing assets served as-is, unknown GET
	// paths fall back to index.html.
	mux.Handle("/", webui.Handler())

	return chain(opts.Config, opts.Logger, mux)
}
