package server_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"connectrpc.com/connect"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// The PDF export is plain HTTP, not Connect (spec §6.3), so none of the
// generated clients reach it and none of the harness's Connect interceptors
// wrap it. These tests drive it the way a browser — and the milestone-8 Python
// repo — will: a GET with a bearer token and a query string.

// exportResponse is what the endpoint said, read into memory so the assertions
// below can look at the bytes and the headers together.
type exportResponse struct {
	Status int
	Header http.Header
	Body   []byte
}

// export issues the download. The x-test-now header is set by hand because it
// is normally attached by a Connect interceptor, and without it two renders of
// one setlist would differ in their /CreationDate and every byte comparison
// here would flap.
func (h *harness) export(t *testing.T, path string) exportResponse {
	t.Helper()
	return h.exportAt(t, path, h.Now)
}

func (h *harness) exportAt(t *testing.T, path string, now time.Time) exportResponse {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.URL+path, nil)
	if err != nil {
		t.Fatalf("building request for %s: %v", path, err)
	}
	req.Header.Set("x-test-now", now.UTC().Format(time.RFC3339))

	resp, err := h.HTTP.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return exportResponse{Status: resp.StatusCode, Header: resp.Header, Body: body}
}

// exportPath is the endpoint's URL. An empty mode omits the parameter entirely
// rather than sending "mode=", which is a different case the tests below pin.
func exportPath(setlistID, mode string) string {
	path := "/export/setlist/" + url.PathEscape(setlistID) + ".pdf"
	if mode != "" {
		path += "?mode=" + url.QueryEscape(mode)
	}
	return path
}

// wantPDF asserts a successful download and returns its bytes.
func (r exportResponse) wantPDF(t *testing.T) []byte {
	t.Helper()

	if r.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", r.Status, first(r.Body, 200))
	}
	if !bytes.HasPrefix(r.Body, []byte("%PDF-")) {
		t.Fatalf("body is not a PDF: %q", first(r.Body, 32))
	}
	if got := r.Header.Get("Content-Type"); got != "application/pdf" {
		t.Errorf("Content-Type = %q, want application/pdf", got)
	}
	if got := r.Header.Get("Content-Length"); got != fmt.Sprint(len(r.Body)) {
		t.Errorf("Content-Length = %q, but the body is %d bytes", got, len(r.Body))
	}
	// A setlist changes between prints and its URL does not.
	if got := r.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	return r.Body
}

func first(b []byte, n int) []byte {
	if len(b) < n {
		return b
	}
	return b[:n]
}

// aSetlist builds a two-bit setlist and returns its id.
func (h *harness) aSetlist(t *testing.T, name string) string {
	t.Helper()

	setlist := h.createSetlist(t, setlistFixture{Name: name, TargetSec: 600})
	opener := h.createBit(t, bitFixture{
		Title:       "Şişli'de otopark",
		Premise:     ptr("what parking does to people"),
		Body:        "beat one\nbeat two",
		DurationSec: 240,
	})
	closer := h.createBit(t, bitFixture{
		Title:       "Iğdır'a giden yol",
		Body:        "the closer's body",
		DurationSec: 300,
	})

	if _, err := h.reorder(t, setlist.GetId(), setlist.GetVersion(),
		[]string{opener.GetId(), closer.GetId()}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	return setlist.GetId()
}

func TestExport_BothModes(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	id := h.aSetlist(t, "Açılış Seti")

	full := h.export(t, exportPath(id, "full")).wantPDF(t)
	beats := h.export(t, exportPath(id, "beats")).wantPDF(t)

	if bytes.Equal(full, beats) {
		t.Error("full and beats produced identical documents")
	}
}

// A bare export URL must hand back the document that contains everything:
// defaulting to the beat sheet would drop every body silently.
func TestExport_DefaultsToFull(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	id := h.aSetlist(t, "Açılış Seti")

	bare := h.export(t, exportPath(id, "")).wantPDF(t)
	full := h.export(t, exportPath(id, "full")).wantPDF(t)
	if !bytes.Equal(bare, full) {
		t.Error("an absent ?mode= did not render the full document")
	}

	// An empty ?mode= is the same absence, spelled differently.
	empty := h.export(t, "/export/setlist/"+id+".pdf?mode=").wantPDF(t)
	if !bytes.Equal(empty, full) {
		t.Error("an empty ?mode= did not render the full document")
	}
}

// Spec §4.5: the beat sheet is title and premise only. This is the assertion
// that it genuinely carries no body — the bytes cannot move when only a body
// changes — while the full document must move.
func TestExport_BeatSheetCarriesNoBody(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	// Two setlists identical in everything the beat sheet prints, differing
	// only in the one thing it must not.
	build := func(body string) string {
		setlist := h.createSetlist(t, setlistFixture{Name: "Aynı Set", TargetSec: 600})
		bit := h.createBit(t, bitFixture{
			Title:       "Aynı başlık",
			Premise:     ptr("the same premise"),
			Body:        body,
			DurationSec: 240,
		})
		if _, err := h.reorder(t, setlist.GetId(), setlist.GetVersion(),
			[]string{bit.GetId()}); err != nil {
			t.Fatalf("reorder: %v", err)
		}
		return setlist.GetId()
	}

	one, two := build("the first body"), build("a completely different body")

	if !bytes.Equal(
		h.export(t, exportPath(one, "beats")).wantPDF(t),
		h.export(t, exportPath(two, "beats")).wantPDF(t),
	) {
		t.Error("a body change moved the beat sheet, which must not print bodies")
	}
	if bytes.Equal(
		h.export(t, exportPath(one, "full")).wantPDF(t),
		h.export(t, exportPath(two, "full")).wantPDF(t),
	) {
		t.Error("a body change did not reach the full document")
	}
}

// The number on the page has to be the number on the screen (spec §4.3). The
// handler builds the same Setlist proto the builder renders, so a duration
// that the RPC counts must move the printout.
func TestExport_PrintsTheServersOwnDurations(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	build := func(durationSec, targetSec int32) string {
		setlist := h.createSetlist(t, setlistFixture{Name: "Süre", TargetSec: targetSec})
		bit := h.createBit(t, bitFixture{
			Title:       "Aynı başlık",
			Body:        "the same body",
			DurationSec: durationSec,
		})
		if _, err := h.reorder(t, setlist.GetId(), setlist.GetVersion(),
			[]string{bit.GetId()}); err != nil {
			t.Fatalf("reorder: %v", err)
		}
		return setlist.GetId()
	}

	base := build(240, 600)
	for _, tt := range []struct {
		name string
		id   string
	}{
		{name: "the bit's estimate", id: build(300, 600)},
		{name: "the setlist's target", id: build(240, 900)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, mode := range []string{"full", "beats"} {
				if bytes.Equal(
					h.export(t, exportPath(base, mode)).wantPDF(t),
					h.export(t, exportPath(tt.id, mode)).wantPDF(t),
				) {
					t.Errorf("%s: changing %s did not reach the %s document",
						mode, tt.name, mode)
				}
			}
		})
	}
}

// Spec §4.1: an archived bit stays on its setlist and still counts. It must
// therefore still export, rather than 500ing or vanishing.
func TestExport_ArchivedBitStillPrints(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	setlist := h.createSetlist(t, setlistFixture{Name: "Arşiv"})
	bit := h.createBit(t, bitFixture{Title: "eski", Body: "eski gövde", DurationSec: 120})
	if _, err := h.reorder(t, setlist.GetId(), setlist.GetVersion(),
		[]string{bit.GetId()}); err != nil {
		t.Fatalf("reorder: %v", err)
	}

	before := h.export(t, exportPath(setlist.GetId(), "full")).wantPDF(t)
	if _, err := h.Bits.ArchiveBit(h.Ctx(t), connect.NewRequest(&setlistv1.ArchiveBitRequest{
		BitId: bit.GetId(),
	})); err != nil {
		t.Fatalf("ArchiveBit: %v", err)
	}
	after := h.export(t, exportPath(setlist.GetId(), "full")).wantPDF(t)

	if bytes.Equal(before, after) {
		t.Error("archiving a bit did not flag it on the printout")
	}
	// And the beat sheet still lists it, rather than dropping the slot.
	h.export(t, exportPath(setlist.GetId(), "beats")).wantPDF(t)
}

func TestExport_EmptySetlist(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	setlist := h.createSetlist(t, setlistFixture{Name: "Boş Set"})

	for _, mode := range []string{"full", "beats"} {
		h.export(t, exportPath(setlist.GetId(), mode)).wantPDF(t)
	}
}

// Spec §4.5: a beat sheet needing a second page has failed at its job, so it
// is still rendered — but never silently.
func TestExport_OverflowIsAnnounced(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	setlist := h.createSetlist(t, setlistFixture{Name: "Çok Uzun"})

	bitIDs := make([]string, 0, 40)
	for i := range 40 {
		bit := h.createBit(t, bitFixture{
			Title:       fmt.Sprintf("bit number %d", i),
			Premise:     ptr("a premise that takes up its share of the line"),
			DurationSec: 60,
		})
		bitIDs = append(bitIDs, bit.GetId())
	}
	if _, err := h.reorder(t, setlist.GetId(), setlist.GetVersion(), bitIDs); err != nil {
		t.Fatalf("reorder: %v", err)
	}

	beats := h.export(t, exportPath(setlist.GetId(), "beats"))
	beats.wantPDF(t)
	if got := beats.Header.Get("x-setlist-export-overflow"); got != "true" {
		t.Errorf("overflow header = %q, want true for a 40-bit beat sheet", got)
	}

	// The full document is meant to run long; it never claims overflow.
	full := h.export(t, exportPath(setlist.GetId(), "full"))
	full.wantPDF(t)
	if got := full.Header.Get("x-setlist-export-overflow"); got != "" {
		t.Errorf("full document set the overflow header to %q", got)
	}
}

// A short set must NOT be flagged, or the warning means nothing.
func TestExport_ShortSetIsNotFlagged(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	id := h.aSetlist(t, "Kısa")

	resp := h.export(t, exportPath(id, "beats"))
	resp.wantPDF(t)
	if got := resp.Header.Get("x-setlist-export-overflow"); got != "" {
		t.Errorf("a two-bit beat sheet was flagged as overflowing (%q)", got)
	}
}

// The material is Turkish and so is the printer. The ASCII filename= fallback
// must stay ASCII, and filename*= must carry the real name.
func TestExport_ContentDisposition(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	tests := []struct {
		name         string
		setlistName  string
		mode         string
		wantContains []string
	}{
		{
			name:        "a Turkish name survives in filename*",
			setlistName: "Açılış Seti",
			mode:        "beats",
			// "Açılış Seti (beats).pdf", percent-encoded as UTF-8.
			wantContains: []string{
				`filename="A-l-Seti-beats.pdf"`,
				"filename*=UTF-8''A%C3%A7%C4%B1l%C4%B1%C5%9F%20Seti%20%28beats%29.pdf",
			},
		},
		{
			name:         "an ASCII name needs no escaping",
			setlistName:  "Late Show",
			mode:         "full",
			wantContains: []string{`filename="Late-Show-full.pdf"`, "Late%20Show%20%28full%29.pdf"},
		},
		{
			name:         "a name with no ASCII at all still yields a usable fallback",
			setlistName:  "开放麦",
			mode:         "beats",
			wantContains: []string{`filename="setlist-beats.pdf"`},
		},
		{
			name:        "quotes and semicolons cannot break out of the header",
			setlistName: `a"b;c`,
			mode:        "full",
			// The fallback drops them; the encoded form escapes them.
			wantContains: []string{`filename="a-b-c-full.pdf"`, "%22", "%3B"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setlist := h.createSetlist(t, setlistFixture{Name: tt.setlistName})
			resp := h.export(t, exportPath(setlist.GetId(), tt.mode))
			resp.wantPDF(t)

			got := resp.Header.Get("Content-Disposition")
			if !bytes.HasPrefix([]byte(got), []byte("attachment; ")) {
				t.Errorf("Content-Disposition = %q, want an attachment", got)
			}
			for _, want := range tt.wantContains {
				if !bytes.Contains([]byte(got), []byte(want)) {
					t.Errorf("Content-Disposition = %q, want it to contain %q", got, want)
				}
			}
		})
	}
}

func TestExport_Errors(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	id := h.aSetlist(t, "Açılış Seti")

	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "unknown mode", path: exportPath(id, "sheet"), want: http.StatusBadRequest},
		{name: "mode is case sensitive", path: exportPath(id, "Full"), want: http.StatusBadRequest},
		{name: "id is not a uuid", path: exportPath("not-a-uuid", "full"), want: http.StatusBadRequest},
		{
			name: "a well-formed id that is not a setlist",
			path: exportPath("0195f0a0-0000-7000-8000-000000000000", "full"),
			want: http.StatusNotFound,
		},
		{
			// /export is the API's namespace, not the SPA's: an unknown
			// extension is a 404, never a PDF wearing a lying extension and
			// never index.html.
			name: "another extension is not this route",
			path: "/export/setlist/" + id + ".html",
			want: http.StatusNotFound,
		},
		{name: "no extension at all", path: "/export/setlist/" + id, want: http.StatusNotFound},
		{
			name: "the extension is checked before the id",
			path: "/export/setlist/not-a-uuid.html",
			want: http.StatusNotFound,
		},
		// Nothing under /export may render the SPA. index.html with a 200 is
		// what a browser saves as an unopenable PDF, and it looks like the
		// export is broken rather than the wiring.
		{name: "a deeper path", path: "/export/setlist/" + id + "/pdf", want: http.StatusNotFound},
		{name: "the bare namespace", path: "/export/", want: http.StatusNotFound},
		{name: "an unknown resource", path: "/export/show/" + id + ".pdf", want: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := h.export(t, tt.path)
			if resp.Status != tt.want {
				t.Errorf("status = %d, want %d (body: %s)",
					resp.Status, tt.want, first(resp.Body, 200))
			}
			if bytes.HasPrefix(resp.Body, []byte("%PDF-")) {
				t.Error("a path that is not the export route was served a PDF")
			}
			// The SPA fallback answers index.html with a 200 for any GET path
			// the mux does not know. Under /export that is indistinguishable
			// from a successful download until the file will not open.
			if ct := resp.Header.Get("Content-Type"); bytes.Contains([]byte(ct), []byte("text/html")) {
				t.Errorf("Content-Type = %q: /export fell through to the SPA", ct)
			}
		})
	}
}

// Spec §8.3: only the health probes are exempt from the bearer token. The
// export is a deep link that a browser will follow, which is exactly the kind
// of path that gets accidentally exempted.
func TestExport_RequiresTheBearerToken(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	id := h.aSetlist(t, "Açılış Seti")

	// A client with NO harness transport, so no Authorization header.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		h.URL+exportPath(id, "beats"), nil)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Error("an unauthenticated request was served a PDF")
	}
}

// Two exports of an unchanged setlist at one instant are byte-identical, which
// is what lets the milestone-8 suite assert on an export at all.
func TestExport_IsDeterministic(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	id := h.aSetlist(t, "Açılış Seti")

	for _, mode := range []string{"full", "beats"} {
		t.Run(mode, func(t *testing.T) {
			a := h.export(t, exportPath(id, mode)).wantPDF(t)
			b := h.export(t, exportPath(id, mode)).wantPDF(t)
			if !bytes.Equal(a, b) {
				t.Errorf("two exports differ (%d vs %d bytes)", len(a), len(b))
			}

			// And the clock reaching the document is what makes that a real
			// assertion rather than a constant.
			later := h.exportAt(t, exportPath(id, mode), h.Now.AddDate(0, 0, 1)).wantPDF(t)
			if bytes.Equal(a, later) {
				t.Error("x-test-now did not reach the rendered document")
			}
		})
	}
}

// Without a pool the route still exists; it reports the database, exactly as
// /readyz does. A 404 here would send someone hunting for a routing bug.
func TestExport_WithoutADatabase(t *testing.T) {
	t.Parallel()

	h := newBareHarness(t)
	resp := h.export(t, exportPath("0195f0a0-0000-7000-8000-000000000000", "full"))
	if resp.Status != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503 (body: %s)", resp.Status, first(resp.Body, 200))
	}
}
