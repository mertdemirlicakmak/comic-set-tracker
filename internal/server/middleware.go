package server

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mertdemirlicakmak/comic-set-tracker/internal/clock"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/config"
)

const (
	requestIDHeader = "x-request-id"
	testNowHeader   = "x-test-now"
)

type requestIDKey struct{}

// requestIDFromContext returns the request ID stamped by requestIDMiddleware,
// or "" when the middleware did not run.
func requestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// chain wraps next in the single middleware stack that covers the whole mux,
// Connect handlers included. Outermost first:
// request-id -> slog logging -> clock injection -> bearer auth.
func chain(cfg *config.Config, logger *slog.Logger, next http.Handler) http.Handler {
	h := authMiddleware(cfg.AuthToken, next)
	h = clockMiddleware(cfg.AppEnv, h)
	h = loggingMiddleware(logger, h)
	return requestIDMiddleware(h)
}

// requestIDMiddleware accepts an inbound x-request-id or generates a UUIDv7,
// echoes it in the response header, and stores it in the context for the
// logging middleware.
func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeader)
		if id == "" {
			id = newRequestID()
		}
		w.Header().Set(requestIDHeader, id)
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func newRequestID() string {
	id, err := uuid.NewV7()
	if err != nil {
		// NewV7 fails only when the entropy source does; a random v4 keeps
		// the request traceable rather than failing it.
		return uuid.NewString()
	}
	return id.String()
}

// statusRecorder captures the status code for the request log line.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (rec *statusRecorder) WriteHeader(code int) {
	rec.status = code
	rec.wroteHeader = true
	rec.ResponseWriter.WriteHeader(code)
}

func (rec *statusRecorder) Write(b []byte) (int, error) {
	// An implicit 200 from the first Write counts as headers sent.
	rec.wroteHeader = true
	return rec.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (rec *statusRecorder) Unwrap() http.ResponseWriter { return rec.ResponseWriter }

// Flush keeps streaming responses working through the wrapper.
func (rec *statusRecorder) Flush() {
	if f, ok := rec.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// loggingMiddleware emits one structured JSON line per request. The line is
// emitted from a defer so that a panicking handler still produces one —
// otherwise the worst failures would be the only untraceable ones (spec §9).
// Panics are recovered here: the panic and stack are logged with the
// request_id, and a 500 is written when the handler had not yet sent headers.
func loggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The one sanctioned direct time.Now use outside the clock package:
		// duration measurement is observability, not domain time.
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		defer func() {
			panicked := recover()
			// ErrAbortHandler is the sanctioned way to abort a response;
			// net/http suppresses its stack trace, so it is logged as a
			// normal request line and re-panicked below.
			abort := panicked == http.ErrAbortHandler

			if panicked != nil && !abort && !rec.wroteHeader {
				http.Error(rec, "internal server error", http.StatusInternalServerError)
			}

			attrs := []slog.Attr{
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
				slog.String("request_id", requestIDFromContext(r.Context())),
			}
			level := slog.LevelInfo
			if panicked != nil && !abort {
				level = slog.LevelError
				attrs = append(attrs,
					slog.Any("panic", panicked),
					slog.String("stack", string(debug.Stack())),
				)
			}
			logger.LogAttrs(r.Context(), level, "request", attrs...)

			if abort {
				panic(panicked)
			}
		}()

		next.ServeHTTP(rec, r)
	})
}

// clockMiddleware injects the Clock for the request. An x-test-now header
// (RFC3339) freezes the clock — honored ONLY when APP_ENV=test; in every
// other environment the header is ignored and the real clock is injected.
func clockMiddleware(appEnv string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := clock.Real()
		if appEnv == config.EnvTest {
			if hdr := r.Header.Get(testNowHeader); hdr != "" {
				t, err := time.Parse(time.RFC3339, hdr)
				if err != nil {
					// Test-only surface: fail loudly instead of silently
					// running the suite against the wall clock.
					http.Error(w, "invalid x-test-now header: must be RFC3339", http.StatusBadRequest)
					return
				}
				c = clock.Fixed(t)
			}
		}
		next.ServeHTTP(w, r.WithContext(clock.NewContext(r.Context(), c)))
	})
}

// authMiddleware enforces the single bearer token (spec §8.3). Only the
// health probes are exempt so CI wait loops and Kubernetes need no token.
func authMiddleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}

		presented, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		badToken := subtle.ConstantTimeCompare([]byte(presented), []byte(token)) != 1
		if !ok || badToken {
			w.Header().Set("WWW-Authenticate", `Bearer realm="setlist"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}
