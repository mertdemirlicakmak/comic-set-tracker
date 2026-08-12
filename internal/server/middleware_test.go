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

	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1/testv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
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

// The SPA has to be downloadable before it can ask for a token: TokenGate
// ships inside the bundle. Gating it means a cold browser gets a raw 401 and
// no way to recover, which is what kept this app working only behind the Vite
// dev server. Deep links matter as much as "/" — a phone opening a setlist
// link lands on one.
func TestChain_AuthServesTheSPAWithoutAToken(t *testing.T) {
	t.Parallel()

	handler := New(Options{Config: testConfig(config.EnvDev), Logger: discardLogger()})

	paths := []string{
		"/",
		"/setlists",
		"/setlists/019ff639-4f96-7603-a868-5f22fa60aa1d",
		"/bits/019ff639-4f96-7603-a868-5f22fa60aa1d/versions",
		"/assets/index-B1m_yS_s.js",
		"/favicon.ico",
		// Starts like the export namespace but is not under it, so it is a
		// perfectly ordinary SPA route.
		"/exported",
	}

	for _, path := range paths {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(method+" "+path, func(t *testing.T) {
				t.Parallel()

				req := httptest.NewRequest(method, path, nil)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				if rec.Code == http.StatusUnauthorized {
					t.Errorf("%s %s = 401; the SPA must load before it can ask for a token", method, path)
				}
			})
		}
	}
}

// The other half: nothing that carries material may be readable without the
// token. A GET is the case that matters — every RPC is a POST and is gated by
// method alone, so a service missing from gatedPrefixes would show up here and
// nowhere else, as a 200 of index.html instead of a 401.
func TestChain_AuthGatesEverythingThatCarriesData(t *testing.T) {
	t.Parallel()

	handler := New(Options{Config: testConfig(config.EnvTest), Logger: discardLogger()})

	paths := []string{
		"/setlist.v1.BitService/ListBits",
		"/setlist.v1.SetlistService/ListSetlists",
		"/setlist.v1.TagService/ListTags",
		"/setlist.v1.VenueService/ListVenues",
		"/setlist.v1.ShowService/ListShows",
		"/setlist.test.v1.TestService/Reset",
		"/export/setlist/019ff639-4f96-7603-a868-5f22fa60aa1d.pdf",
		"/export/setlist/019ff639-4f96-7603-a868-5f22fa60aa1d.pdf?mode=beats",
		"/export/",
		// ServeMux redirects this to "/export/"; the redirect must not be the
		// one thing outside the token.
		"/export",
	}

	for _, path := range paths {
		for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
			t.Run(method+" "+path, func(t *testing.T) {
				t.Parallel()

				req := httptest.NewRequest(method, path, nil)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusUnauthorized {
					t.Errorf("%s %s = %d, want 401", method, path, rec.Code)
				}
			})
		}
	}
}

// A write to an SPA path is not a read of the SPA. Only GET and HEAD are ever
// exempt, so a POST to "/" is gated like anything else.
func TestChain_AuthGatesWritesToSPAPaths(t *testing.T) {
	t.Parallel()

	handler := New(Options{Config: testConfig(config.EnvDev), Logger: discardLogger()})

	for _, method := range []string{
		http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
	} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(method, "/", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s / = %d, want 401", method, rec.Code)
			}
		})
	}
}

// gatedPrefixes is built from the generated service names so a proto rename
// moves it or breaks the build. This pins the other half: that the list still
// covers every service the mux actually registers.
func TestGatedPrefixes_CoverEveryConnectService(t *testing.T) {
	t.Parallel()

	services := []string{
		setlistv1connect.BitServiceName,
		setlistv1connect.SetlistServiceName,
		setlistv1connect.TagServiceName,
		setlistv1connect.VenueServiceName,
		setlistv1connect.ShowServiceName,
		testv1connect.TestServiceName,
	}

	for _, name := range services {
		path := "/" + name + "/SomeMethod"
		if !needsToken(httptest.NewRequest(http.MethodGet, path, nil)) {
			t.Errorf("GET %s is not gated; add %q to gatedPrefixes", path, "/"+name+"/")
		}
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
