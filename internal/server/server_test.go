package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	testv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1/testv1connect"
	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/config"
)

// authTransport adds the bearer token to every request.
type authTransport struct {
	token string
	base  http.RoundTripper
}

func (t *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(req)
}

func newTestServer(t *testing.T, appEnv string) *httptest.Server {
	t.Helper()

	handler := New(Options{Config: testConfig(appEnv), Logger: discardLogger()})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func authedClient(srv *httptest.Server) *http.Client {
	return &http.Client{
		Transport: &authTransport{token: testToken, base: srv.Client().Transport},
	}
}

func TestNew_UnbuiltServicesReturnUnimplemented(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, config.EnvDev)
	client := setlistv1connect.NewVenueServiceClient(authedClient(srv), srv.URL)

	// VenueService, not SetlistService: setlists were built at milestone 2, so
	// they no longer answer from a stub. Venues arrive at milestone 5.
	//
	// A request that passes protovalidate, so the stub itself answers.
	_, err := client.CreateVenue(context.Background(), connect.NewRequest(&setlistv1.CreateVenueRequest{
		Name:     "the cellar",
		City:     "Istanbul",
		RoomType: setlistv1.RoomType_ROOM_TYPE_CLUB,
	}))
	if err == nil {
		t.Fatal("CreateVenue succeeded, want CodeUnimplemented from the stub")
	}
	if got := connect.CodeOf(err); got != connect.CodeUnimplemented {
		t.Errorf("CreateVenue error code = %v, want %v", got, connect.CodeUnimplemented)
	}
}

// TestNew_BitServiceUnimplementedWithoutDatabase pins the nil-pool fallback in
// New: the milestone-1 services need a store, and without one they must
// degrade to Unimplemented rather than panicking on the first request. Only
// the unit tests in this file ever hit that path — cmd/server exits when
// db.NewPool fails.
func TestNew_BitServiceUnimplementedWithoutDatabase(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, config.EnvDev)
	client := setlistv1connect.NewBitServiceClient(authedClient(srv), srv.URL)

	_, err := client.CreateBit(context.Background(), connect.NewRequest(&setlistv1.CreateBitRequest{
		Title:                "opener",
		Body:                 "the bit text",
		EstimatedDurationSec: 60,
	}))
	if err == nil {
		t.Fatal("CreateBit succeeded without a database, want CodeUnimplemented")
	}
	if got := connect.CodeOf(err); got != connect.CodeUnimplemented {
		t.Errorf("CreateBit error code = %v, want %v", got, connect.CodeUnimplemented)
	}
}

func TestNew_ValidateInterceptorRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, config.EnvDev)
	client := setlistv1connect.NewBitServiceClient(authedClient(srv), srv.URL)

	// Empty title violates the proto's min_len constraint; protovalidate
	// must reject it before the stub handler is reached.
	_, err := client.CreateBit(context.Background(), connect.NewRequest(&setlistv1.CreateBitRequest{
		Title:                "",
		EstimatedDurationSec: 60,
	}))
	if err == nil {
		t.Fatal("CreateBit succeeded, want CodeInvalidArgument from protovalidate")
	}
	if got := connect.CodeOf(err); got != connect.CodeInvalidArgument {
		t.Errorf("CreateBit error code = %v, want %v", got, connect.CodeInvalidArgument)
	}
}

func TestNew_ValidateRejectsCalendarImpossibleDates(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, config.EnvDev)
	client := setlistv1connect.NewShowServiceClient(authedClient(srv), srv.URL)

	tests := []struct {
		name string
		date string
		// CodeInvalidArgument means protovalidate rejected the date;
		// CodeUnimplemented means it passed validation and hit the stub.
		want connect.Code
	}{
		{name: "well-formed but impossible feb 30", date: "2026-02-30", want: connect.CodeInvalidArgument},
		{name: "well-formed but impossible apr 31", date: "2026-04-31", want: connect.CodeInvalidArgument},
		{name: "feb 29 in a non-leap year", date: "2026-02-29", want: connect.CodeInvalidArgument},
		{name: "feb 29 in a non-leap century", date: "2100-02-29", want: connect.CodeInvalidArgument},
		{name: "feb 29 in a leap year", date: "2024-02-29", want: connect.CodeUnimplemented},
		{name: "feb 29 in a leap century", date: "2000-02-29", want: connect.CodeUnimplemented},
		{name: "ordinary valid date", date: "2026-12-31", want: connect.CodeUnimplemented},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := client.CreateShow(context.Background(), connect.NewRequest(&setlistv1.CreateShowRequest{
				VenueId:  "0195d3f8-6f4a-7bbb-8000-000000000001",
				Date:     tt.date,
				ShowType: setlistv1.ShowType_SHOW_TYPE_LINEUP,
			}))
			if err == nil {
				t.Fatalf("CreateShow(date=%q) succeeded, want code %v", tt.date, tt.want)
			}
			if got := connect.CodeOf(err); got != tt.want {
				t.Errorf("CreateShow(date=%q) code = %v, want %v", tt.date, got, tt.want)
			}
		})
	}
}

func TestNew_TestServiceRegisteredOnlyInTestEnv(t *testing.T) {
	t.Parallel()

	t.Run("registered when APP_ENV=test", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, config.EnvTest)
		client := testv1connect.NewTestServiceClient(authedClient(srv), srv.URL)

		// The route exists; with no pool wired the handler reports
		// failed_precondition rather than a routing error.
		_, err := client.Reset(context.Background(), connect.NewRequest(&testv1.ResetRequest{}))
		if err == nil {
			t.Fatal("Reset succeeded without a database, want CodeFailedPrecondition")
		}
		if got := connect.CodeOf(err); got != connect.CodeFailedPrecondition {
			t.Errorf("Reset error code = %v, want %v", got, connect.CodeFailedPrecondition)
		}
	})

	t.Run("absent when APP_ENV=dev", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, config.EnvDev)

		// The TestService route must not exist; the POST falls through to
		// the SPA handler, which only accepts GET/HEAD.
		req, err := http.NewRequest(
			http.MethodPost,
			srv.URL+testv1connect.TestServiceResetProcedure,
			strings.NewReader("{}"),
		)
		if err != nil {
			t.Fatalf("building request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := authedClient(srv).Do(req)
		if err != nil {
			t.Fatalf("POST Reset: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("status = %d, want %d (SPA fallback, not a registered TestService)",
				resp.StatusCode, http.StatusMethodNotAllowed)
		}
	})
}

func TestNew_SPAFallbackServed(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, config.EnvDev)
	client := authedClient(srv)

	for _, path := range []string{"/", "/library/bits"} {
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("GET %s: reading body: %v", path, err)
		}

		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", path, resp.StatusCode, http.StatusOK)
			continue
		}
		if !strings.Contains(string(body), "frontend is not built") {
			t.Errorf("GET %s did not serve the placeholder index.html", path)
		}
	}
}
