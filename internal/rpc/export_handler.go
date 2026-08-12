package rpc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/clock"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/export"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// ExportHandler serves GET /export/setlist/{id}.pdf?mode=full|beats.
//
// It is plain net/http, not Connect, and that asymmetry is deliberate (spec
// §6.3) — but it lives HERE rather than in internal/server because the numbers
// on the page have to be the numbers on the screen. estimated_duration_sec is
// summed in setlistToProto (spec §4.3 puts the arithmetic on the server), so
// this builds the very same *setlistv1.Setlist the builder renders and
// flattens that. A second, parallel load path in internal/server would be one
// refactor away from printing a total the app never showed.
type ExportHandler struct {
	store *store.Store
}

// NewExportHandler builds the handler over an open store.
func NewExportHandler(st *store.Store) *ExportHandler { return &ExportHandler{store: st} }

var _ http.Handler = (*ExportHandler)(nil)

// OverflowHeader is set when a beat sheet did not fit one page (spec §4.5).
// The PDF says so on its own face too; the header is what lets the app tell
// you before you have opened the file you were about to print.
const OverflowHeader = "x-setlist-export-overflow"

func (h *ExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// The route is registered as {file} rather than {id}.pdf because a
	// ServeMux wildcard has to be a whole path segment, so the extension is
	// split off here. Anything else under /export/setlist/ is not a route:
	// serving it would mean answering an unknown extension with a PDF.
	name, isPDF := strings.CutSuffix(r.PathValue("file"), ".pdf")
	if !isPDF {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	setlistID, err := uuid.Parse(name)
	if err != nil {
		http.Error(w, "setlist id must be a UUID", http.StatusBadRequest)
		return
	}

	mode, err := export.ParseMode(r.URL.Query().Get("mode"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	setlist, bodies, err := h.load(ctx, setlistID, mode)
	if err != nil {
		if errors.Is(err, errSetlistNotFound) {
			http.Error(w, "setlist not found", http.StatusNotFound)
			return
		}
		// Deliberately not err.Error(): this is the one handler whose errors do
		// not pass through errorLogInterceptor, and a raw pgx error is not
		// something to hand a browser. The logging middleware still records the
		// 500 against the request id.
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	doc := docFrom(setlist, bodies, clock.FromContext(ctx).Now())
	result, err := export.Render(doc, mode)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Everything is rendered into memory before a single byte goes out, so a
	// render failure is a clean 500 rather than a truncated PDF the browser has
	// already begun saving.
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", strconv.Itoa(len(result.PDF)))
	w.Header().Set("Content-Disposition", contentDisposition(setlist.GetName(), mode))
	// A setlist changes between prints and its URL does not. A cached copy is
	// the wrong set, silently.
	w.Header().Set("Cache-Control", "no-store")
	if result.Overflow {
		w.Header().Set(OverflowHeader, "true")
	}
	_, _ = w.Write(result.PDF)
}

// errSetlistNotFound is the handler's own "no such setlist". The rpc package's
// notFound() builds a *connect.Error, which would be a lie here: nothing on
// this path speaks Connect and no interceptor would translate it.
var errSetlistNotFound = errors.New("setlist not found")

// load reads the setlist exactly as GetSetlist does — the row first, then its
// items, for the same concurrency reason spelled out there — and then fills in
// the bit bodies, which the Setlist proto does not carry.
//
// Bodies are keyed by bit id. Only ModeFull needs them; a beat sheet is title
// and premise only (spec §4.5), so the stage artifact costs one query fewer.
func (h *ExportHandler) load(
	ctx context.Context,
	setlistID uuid.UUID,
	mode export.Mode,
) (*setlistv1.Setlist, map[string]string, error) {
	q := h.store.Q()

	row, err := q.GetSetlist(ctx, setlistID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, errSetlistNotFound
		}
		return nil, nil, fmt.Errorf("loading setlist: %w", err)
	}

	items, err := loadSetlistItems(ctx, q, []uuid.UUID{setlistID})
	if err != nil {
		return nil, nil, err
	}
	setlist := setlistToProto(row, items[setlistID])

	if mode != export.ModeFull {
		return setlist, nil, nil
	}
	bodies, err := loadBitBodies(ctx, q, setlist.GetItems())
	if err != nil {
		return nil, nil, err
	}
	return setlist, bodies, nil
}

// loadBitBodies returns each bit's CURRENT version body, keyed by bit id, in
// one query for the whole setlist rather than one per bit.
//
// A bit whose current_version_id is unset is skipped rather than failing the
// export: the column is nullable because the bit row is inserted before its
// first version (migrations/0001_schema.sql), and a printout missing one body
// beats a 500 twenty minutes before a set.
func loadBitBodies(
	ctx context.Context,
	q *store.Queries,
	items []*setlistv1.SetlistItem,
) (map[string]string, error) {
	versionIDs := make([]uuid.UUID, 0, len(items))
	bitByVersion := make(map[uuid.UUID]string, len(items))
	for _, item := range items {
		raw := item.GetBit().GetCurrentVersionId()
		if raw == "" {
			continue
		}
		versionID, err := uuid.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("parsing current version id %q: %w", raw, err)
		}
		versionIDs = append(versionIDs, versionID)
		bitByVersion[versionID] = item.GetBitId()
	}
	if len(versionIDs) == 0 {
		return nil, nil
	}

	rows, err := q.ListBitVersionsByIDs(ctx, versionIDs)
	if err != nil {
		return nil, fmt.Errorf("loading bit bodies: %w", err)
	}

	// Indexed by row.ID, never by position: ListBitVersionsByIDs documents its
	// row order as unspecified and `= ANY` as deduplicating.
	bodies := make(map[string]string, len(rows))
	for _, row := range rows {
		if bitID, ok := bitByVersion[row.ID]; ok {
			bodies[bitID] = row.Body
		}
	}
	return bodies, nil
}

// docFrom flattens the proto into the render package's input. This mapping is
// the whole of the export layer's knowledge of protos, which is what keeps
// internal/export testable without a server.
func docFrom(
	setlist *setlistv1.Setlist,
	bodies map[string]string,
	now time.Time,
) export.Doc {
	items := make([]export.Item, 0, len(setlist.GetItems()))
	for _, item := range setlist.GetItems() {
		bit := item.GetBit()
		items = append(items, export.Item{
			// The stored position, not the loop index: they agree for every
			// list a reorder wrote, and if they ever disagree the stored one is
			// what the builder showed.
			Position:    int(item.GetPosition()),
			Title:       bit.GetTitle(),
			Premise:     bit.GetPremise(),
			Body:        bodies[item.GetBitId()],
			DurationSec: bit.GetEstimatedDurationSec(),
			Archived:    bit.GetArchivedAt() != nil,
		})
	}

	return export.Doc{
		Name:      setlist.GetName(),
		TargetSec: setlist.GetTargetDurationSec(),
		TotalSec:  setlist.GetEstimatedDurationSec(),
		Items:     items,
		Now:       now,
	}
}

// contentDisposition names the download after the setlist.
//
// Two spellings of the filename, because the material is Turkish: the bare
// filename= parameter is the ASCII fallback, and filename*= carries the real
// name. A browser that understands both prefers filename*, so "Açılış Seti"
// arrives spelled correctly rather than as a row of hyphens.
func contentDisposition(name string, mode export.Mode) string {
	stem := strings.TrimSpace(name)
	if stem == "" {
		stem = "setlist"
	}

	ascii := asciiSlug(stem) + "-" + string(mode) + ".pdf"
	utf8Name := fmt.Sprintf("%s (%s).pdf", stem, mode)
	return fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s",
		ascii, rfc5987(utf8Name))
}

// asciiSlug reduces a name to what a filename= parameter carries without
// quoting games. Runs of rejected runes collapse to a single hyphen, so a
// fully non-Latin name does not come out as thirty of them.
func asciiSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}

	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "setlist"
	}
	return slug
}

// rfc5987 percent-encodes everything outside attr-char (RFC 8187 §3.2.1).
// net/url has no encoder for this set: PathEscape leaves "$&+,;=@" alone, and
// every one of those is a separator in a Content-Disposition parameter list.
func rfc5987(s string) string {
	const attrChar = "!#$&+-.^_`|~"

	var b strings.Builder
	for _, c := range []byte(s) {
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if alnum || strings.IndexByte(attrChar, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}
