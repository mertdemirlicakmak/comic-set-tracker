package server_test

import (
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// TestInternalErrorsAreLoggedNotLeaked pins both halves of
// errorLogInterceptor's job, because they pull in opposite directions and
// neither is visible from any other test:
//
//   - the client gets a bare "internal error" — a wrapped cause reaching the
//     wire would put SQL text and column names in an HTTP response;
//   - the cause reaches the log, keyed by the request id, so a failing test
//     traces to a server-side line (spec §9).
//
// Closing the pool is the cheapest way to make a handler fail for a reason it
// does not classify. Any other unclassifiable failure takes the same path.
func TestInternalErrorsAreLoggedNotLeaked(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	// Not t.Cleanup: the database must be unusable for the rest of THIS test.
	// dbtest's own cleanup closes the pool again, which pgxpool allows.
	h.Pool.Close()

	_, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{}))
	wantCode(t, err, connect.CodeInternal, "")

	if got := connect.CodeOf(err); got != connect.CodeInternal {
		t.Fatalf("code = %v, want %v", got, connect.CodeInternal)
	}

	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		t.Fatalf("error is not a *connect.Error: %v", err)
	}
	if msg := connectErr.Message(); msg != "internal error" {
		t.Errorf("client-visible message = %q, want exactly %q — the cause must not leak", msg, "internal error")
	}
	// Belt and braces: whatever the message says, it must not carry the
	// internals. "closed pool" is what pgx says here.
	for _, leak := range []string{"pool", "closed", "SELECT", "listing bits"} {
		if strings.Contains(strings.ToLower(connectErr.Message()), strings.ToLower(leak)) {
			t.Errorf("client-visible message %q leaks %q", connectErr.Message(), leak)
		}
	}

	logs := h.Logs.String()
	if !strings.Contains(logs, "rpc internal error") {
		t.Fatalf("no internal-error log line; logs were:\n%s", logs)
	}
	if !strings.Contains(logs, "listing bits") {
		t.Errorf("the log line does not carry the wrapped cause; logs were:\n%s", logs)
	}
	if !strings.Contains(logs, "/setlist.v1.BitService/ListBits") {
		t.Errorf("the log line does not name the procedure; logs were:\n%s", logs)
	}
	if !strings.Contains(logs, "request_id") {
		t.Errorf("the log line has no request_id, so it cannot be traced; logs were:\n%s", logs)
	}
}
