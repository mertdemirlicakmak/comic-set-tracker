package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/mertdemirlicakmak/comic-set-tracker/internal/clock"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/config"
)

const testToken = "sekrit-token"

func testConfig(appEnv string) *config.Config {
	return &config.Config{
		AppEnv:      appEnv,
		DatabaseURL: "postgres://unused",
		AuthToken:   testToken,
		Port:        "8080",
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

// probe records what the innermost handler observed after the full chain ran.
type probe struct {
	called    bool
	requestID string
	now       time.Time
}

// newProbeChain builds the real middleware chain around a recording handler.
func newProbeChain(cfg *config.Config, p *probe) http.Handler {
	return chain(cfg, discardLogger(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.called = true
		p.requestID = requestIDFromContext(r.Context())
		p.now = clock.FromContext(r.Context()).Now()
		w.WriteHeader(http.StatusOK)
	}))
}

func doChainRequest(t *testing.T, cfg *config.Config, mutate func(*http.Request)) (*httptest.ResponseRecorder, *probe) {
	t.Helper()

	p := &probe{}
	handler := newProbeChain(cfg, p)

	req := httptest.NewRequest(http.MethodPost, "/setlist.v1.BitService/CreateBit", nil)
	if mutate != nil {
		mutate(req)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec, p
}

func withToken(token string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
	}
}

func TestChain_Auth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		mutate     func(*http.Request)
		wantStatus int
		wantCalled bool
	}{
		{
			name:       "missing token",
			mutate:     nil,
			wantStatus: http.StatusUnauthorized,
			wantCalled: false,
		},
		{
			name:       "wrong token",
			mutate:     withToken("wrong-token"),
			wantStatus: http.StatusUnauthorized,
			wantCalled: false,
		},
		{
			name: "malformed scheme",
			mutate: func(r *http.Request) {
				r.Header.Set("Authorization", "Basic "+testToken)
			},
			wantStatus: http.StatusUnauthorized,
			wantCalled: false,
		},
		{
			name:       "correct token",
			mutate:     withToken(testToken),
			wantStatus: http.StatusOK,
			wantCalled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec, p := doChainRequest(t, testConfig(config.EnvDev), tt.mutate)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if p.called != tt.wantCalled {
				t.Errorf("inner handler called = %v, want %v", p.called, tt.wantCalled)
			}
		})
	}
}

func TestChain_AuthExemptsHealthEndpoints(t *testing.T) {
	t.Parallel()

	// Through the full server, nil pool: /healthz must be 200 and /readyz
	// must be 503 (no database) — neither may be a 401.
	handler := New(Options{Config: testConfig(config.EnvDev), Logger: discardLogger()})

	tests := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{name: "healthz without token", path: "/healthz", wantStatus: http.StatusOK},
		{name: "readyz without token", path: "/readyz", wantStatus: http.StatusServiceUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("GET %s status = %d, want %d", tt.path, rec.Code, tt.wantStatus)
			}
			if rec.Code == http.StatusUnauthorized {
				t.Errorf("GET %s hit the auth middleware; health endpoints must be exempt", tt.path)
			}
		})
	}
}

func TestChain_RequestIDGenerated(t *testing.T) {
	t.Parallel()

	rec, p := doChainRequest(t, testConfig(config.EnvDev), withToken(testToken))

	echoed := rec.Header().Get(requestIDHeader)
	if echoed == "" {
		t.Fatal("response x-request-id is empty, want a generated UUID")
	}
	if _, err := uuid.Parse(echoed); err != nil {
		t.Errorf("response x-request-id %q is not a UUID: %v", echoed, err)
	}
	if p.requestID != echoed {
		t.Errorf("context request_id = %q, want the echoed header %q", p.requestID, echoed)
	}
}

func TestChain_RequestIDInboundPreserved(t *testing.T) {
	t.Parallel()

	const inbound = "test-inbound-request-id-42"
	rec, p := doChainRequest(t, testConfig(config.EnvDev), func(r *http.Request) {
		withToken(testToken)(r)
		r.Header.Set(requestIDHeader, inbound)
	})

	if got := rec.Header().Get(requestIDHeader); got != inbound {
		t.Errorf("response x-request-id = %q, want inbound %q preserved", got, inbound)
	}
	if p.requestID != inbound {
		t.Errorf("context request_id = %q, want inbound %q", p.requestID, inbound)
	}
}

func TestChain_PanicIsRecoveredAndLogged(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	handler := chain(testConfig(config.EnvDev), logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	req := httptest.NewRequest(http.MethodPost, "/setlist.v1.BitService/CreateBit", nil)
	withToken(testToken)(req)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	// The panicking request must still produce a structured log line with a
	// request_id, or the worst failures would be the only untraceable ones.
	var line struct {
		Level     string `json:"level"`
		Status    int    `json:"status"`
		RequestID string `json:"request_id"`
		Panic     string `json:"panic"`
		Stack     string `json:"stack"`
	}
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("no parseable log line after panic: %v (raw %q)", err, buf.String())
	}
	if line.Level != "ERROR" {
		t.Errorf("log level = %q, want ERROR", line.Level)
	}
	if line.Status != http.StatusInternalServerError {
		t.Errorf("logged status = %d, want %d", line.Status, http.StatusInternalServerError)
	}
	if line.Panic != "boom" {
		t.Errorf("logged panic = %q, want %q", line.Panic, "boom")
	}
	if line.Stack == "" {
		t.Error("logged stack is empty")
	}
	if echoed := rec.Header().Get(requestIDHeader); line.RequestID == "" || line.RequestID != echoed {
		t.Errorf("logged request_id = %q, want the echoed header %q", line.RequestID, echoed)
	}
}

func TestChain_ClockHonorsTestNowInTestEnv(t *testing.T) {
	t.Parallel()

	frozen := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	rec, p := doChainRequest(t, testConfig(config.EnvTest), func(r *http.Request) {
		withToken(testToken)(r)
		r.Header.Set(testNowHeader, frozen.Format(time.RFC3339))
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !p.now.Equal(frozen) {
		t.Errorf("clock.Now() = %v, want frozen x-test-now %v", p.now, frozen)
	}
}

func TestChain_ClockIgnoresTestNowOutsideTestEnv(t *testing.T) {
	t.Parallel()

	frozen := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, env := range []string{config.EnvDev, config.EnvProd} {
		t.Run(env, func(t *testing.T) {
			t.Parallel()

			before := time.Now()
			rec, p := doChainRequest(t, testConfig(env), func(r *http.Request) {
				withToken(testToken)(r)
				r.Header.Set(testNowHeader, frozen.Format(time.RFC3339))
			})
			after := time.Now()

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if p.now.Equal(frozen) {
				t.Errorf("clock.Now() = %v; x-test-now was honored in APP_ENV=%s", p.now, env)
			}
			if p.now.Before(before) || p.now.After(after) {
				t.Errorf("clock.Now() = %v, want real time between %v and %v", p.now, before, after)
			}
		})
	}
}

func TestChain_ClockRejectsMalformedTestNow(t *testing.T) {
	t.Parallel()

	rec, p := doChainRequest(t, testConfig(config.EnvTest), func(r *http.Request) {
		withToken(testToken)(r)
		r.Header.Set(testNowHeader, "not-a-timestamp")
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d for malformed x-test-now in test env",
			rec.Code, http.StatusBadRequest)
	}
	if p.called {
		t.Error("inner handler ran despite malformed x-test-now")
	}
}
