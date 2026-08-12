package server_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// The JSON transport is the milestone-8 Python repo's only view of this API
// (spec §9), and Connect marshals with a bare protojson.MarshalOptions{} — no
// EmitUnpopulated, no EmitDefaultValues. These tests pin the resulting wire
// shape, because it is a contract nothing else in the build checks.

// postJSON calls an RPC over plain HTTP/JSON, the way curl or requests would.
func (h *harness) postJSON(t *testing.T, procedure string, body any) (int, map[string]any) {
	t.Helper()

	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("encoding request: %v", err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		h.URL+procedure, bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.HTTP.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", procedure, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading %s body: %v", procedure, err)
	}
	var decoded map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("decoding %s body %q: %v", procedure, raw, err)
		}
	}
	return resp.StatusCode, decoded
}

// TestJSONErrorShape pins how a handler-raised error reaches a JSON client:
// the Connect envelope, the detail's type URL, the human-readable debug
// object, and the base64 value that carries the real message.
func TestJSONErrorShape(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	status, body := h.postJSON(t, "/setlist.v1.BitService/GetBit", map[string]any{
		"bitId": "01950000-0000-7000-8000-0000000000a1",
	})
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", status, http.StatusNotFound)
	}
	if got := body["code"]; got != "not_found" {
		t.Errorf("code = %v, want %q", got, "not_found")
	}

	details, ok := body["details"].([]any)
	if !ok || len(details) == 0 {
		t.Fatalf("details = %v, want at least one entry", body["details"])
	}
	detail, ok := details[0].(map[string]any)
	if !ok {
		t.Fatalf("details[0] = %v, want an object", details[0])
	}
	if got := detail["type"]; got != "setlist.v1.ErrorDetail" {
		t.Errorf("details[0].type = %v, want %q", got, "setlist.v1.ErrorDetail")
	}

	debug, ok := detail["debug"].(map[string]any)
	if !ok {
		t.Fatalf("details[0].debug = %v, want an object", detail["debug"])
	}
	if got := debug["field"]; got != "bit_id" {
		t.Errorf("details[0].debug.field = %v, want %q", got, "bit_id")
	}

	// The authoritative copy is the binary value. Connect writes it with
	// base64.RawStdEncoding (unpadded), so a client that assumes padding must
	// re-pad before decoding — pin that here so the Python repo has a worked
	// example.
	encoded, ok := detail["value"].(string)
	if !ok {
		t.Fatalf("details[0].value = %v, want a string", detail["value"])
	}
	raw, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decoding details[0].value: %v", err)
	}
	var errDetail setlistv1.ErrorDetail
	if err := proto.Unmarshal(raw, &errDetail); err != nil {
		t.Fatalf("decoding ErrorDetail from details[0].value: %v", err)
	}
	if errDetail.GetField() != "bit_id" {
		t.Errorf("decoded ErrorDetail.field = %q, want %q", errDetail.GetField(), "bit_id")
	}
}

// TestDiffBitVersions_JSONShape pins the two protojson behaviours a diff
// renderer will trip over: an empty repeated field is ABSENT, not [], and a
// blank diff line carries no text key at all.
func TestDiffBitVersions_JSONShape(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "json shapes", Body: "alpha"})
	v1 := bit.GetCurrentVersionId()

	revised, err := h.Bits.CreateBitVersion(h.Ctx(t),
		connect.NewRequest(&setlistv1.CreateBitVersionRequest{
			BitId: bit.GetId(), Body: "alpha\n\nbeta",
		}))
	if err != nil {
		t.Fatalf("CreateBitVersion: %v", err)
	}
	v2 := revised.Msg.GetBitVersion().GetId()

	t.Run("identical versions omit hunks entirely", func(t *testing.T) {
		status, body := h.postJSON(t, "/setlist.v1.BitService/DiffBitVersions", map[string]any{
			"bitId": bit.GetId(), "fromVersionId": v1, "toVersionId": v1,
		})
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %v)", status, body)
		}
		if _, present := body["hunks"]; present {
			t.Errorf("hunks key present as %v, want it absent — protojson omits empty repeated fields",
				body["hunks"])
		}
	})

	t.Run("a blank line has no text key and lowerCamel field names", func(t *testing.T) {
		status, body := h.postJSON(t, "/setlist.v1.BitService/DiffBitVersions", map[string]any{
			"bitId": bit.GetId(), "fromVersionId": v1, "toVersionId": v2,
		})
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %v)", status, body)
		}

		hunks, ok := body["hunks"].([]any)
		if !ok || len(hunks) == 0 {
			t.Fatalf("hunks = %v, want at least one", body["hunks"])
		}
		hunk, ok := hunks[0].(map[string]any)
		if !ok {
			t.Fatalf("hunks[0] = %v, want an object", hunks[0])
		}
		if _, present := hunk["fromStartLine"]; !present {
			// fromStartLine is 1 here, so it is present. A hunk starting at
			// line 1 in a zero-valued field would be omitted — which is why
			// the proto constrains it >= 1 rather than allowing 0.
			t.Errorf("hunk keys = %v, want a lowerCamel fromStartLine", keysOf(hunk))
		}

		var sawBlank bool
		lines, _ := hunk["lines"].([]any)
		for _, entry := range lines {
			line, ok := entry.(map[string]any)
			if !ok {
				t.Fatalf("line = %v, want an object", entry)
			}
			if line["type"] == nil {
				t.Errorf("line %v has no type; enums serialize as their string name", line)
			}
			if _, hasText := line["text"]; !hasText {
				sawBlank = true
				if got := line["type"]; got != "DIFF_LINE_TYPE_ADDED" {
					t.Errorf("blank line type = %v, want the string %q",
						got, "DIFF_LINE_TYPE_ADDED")
				}
			}
		}
		if !sawBlank {
			t.Error("no line without a text key; the added blank line must serialize without one")
		}
	})
}

// TestUnauthenticatedShape pins the very first interaction the Python repo
// will have with this API. authMiddleware sits OUTSIDE the Connect mux, so a
// missing token is a plain HTTP 401 with a text body — not a Connect JSON
// envelope. Nothing else in the build checks that.
func TestUnauthenticatedShape(t *testing.T) {
	t.Parallel()

	h := newBareHarness(t)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		h.URL+"/setlist.v1.BitService/ListBits", bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Deliberately NOT h.HTTP: that transport attaches the token.
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST ListBits: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
	if got := resp.Header.Get("WWW-Authenticate"); got != `Bearer realm="setlist"` {
		t.Errorf("WWW-Authenticate = %q, want %q", got, `Bearer realm="setlist"`)
	}
	if got := resp.Header.Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/plain — this is not a Connect error", got)
	}
	if resp.Header.Get("x-request-id") == "" {
		t.Error("no x-request-id on the 401; every response must be traceable (spec §9)")
	}
}

func keysOf(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
