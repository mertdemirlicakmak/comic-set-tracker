package server_test

import (
	"fmt"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// showFixture is the create-a-show helper's input. Zero values are filled in
// with something plausible so a test names only what it cares about.
type showFixture struct {
	VenueID   string
	SetlistID *string
	Date      string
	ShowType  setlistv1.ShowType
	SlotSec   int32
	Audience  *setlistv1.AudienceSizeBucket
	Notes     *string
}

func (h *harness) createShow(t *testing.T, f showFixture) *setlistv1.Show {
	t.Helper()

	if f.VenueID == "" {
		f.VenueID = h.createVenue(t, venueFixture{}).GetId()
	}
	if f.Date == "" {
		f.Date = "2026-03-01"
	}
	if f.ShowType == setlistv1.ShowType_SHOW_TYPE_UNSPECIFIED {
		f.ShowType = setlistv1.ShowType_SHOW_TYPE_LINEUP
	}
	if f.SlotSec == 0 {
		f.SlotSec = 600
	}

	resp, err := h.Shows.CreateShow(h.Ctx(t), connect.NewRequest(&setlistv1.CreateShowRequest{
		VenueId:            f.VenueID,
		SetlistId:          f.SetlistID,
		Date:               f.Date,
		ShowType:           f.ShowType,
		SlotDurationSec:    f.SlotSec,
		AudienceSizeBucket: f.Audience,
		Notes:              f.Notes,
	}))
	if err != nil {
		t.Fatalf("CreateShow(%s): %v", f.Date, err)
	}
	return resp.Msg.GetShow()
}

// aLoggableShow builds a venue, a setlist of n bits, and a show attached to
// it. Returns the show and the setlist's bit ids in position order.
func (h *harness) aLoggableShow(t *testing.T, n int) (*setlistv1.Show, []string) {
	t.Helper()

	setlist := h.createSetlist(t, setlistFixture{Name: "the set"})
	bitIDs := make([]string, 0, n)
	for i := range n {
		bit := h.createBit(t, bitFixture{
			Title:       fmt.Sprintf("bit %d", i+1),
			Body:        fmt.Sprintf("body of bit %d", i+1),
			DurationSec: 180,
		})
		bitIDs = append(bitIDs, bit.GetId())
	}
	if _, err := h.reorder(t, setlist.GetId(), setlist.GetVersion(), bitIDs); err != nil {
		t.Fatalf("reorder: %v", err)
	}

	show := h.createShow(t, showFixture{SetlistID: ptr(setlist.GetId())})
	return show, bitIDs
}

func (h *harness) logShow(
	t *testing.T,
	showID, setlistID, key string,
	entries []*setlistv1.LogEntry,
) (*setlistv1.LogShowResponse, error) {
	t.Helper()

	resp, err := h.Shows.LogShow(h.Ctx(t), connect.NewRequest(&setlistv1.LogShowRequest{
		ShowId:         showID,
		SetlistId:      setlistID,
		Entries:        entries,
		IdempotencyKey: key,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func entry(bitID string, outcome setlistv1.Outcome) *setlistv1.LogEntry {
	return &setlistv1.LogEntry{BitId: bitID, Outcome: outcome}
}

func TestCreateShow(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	venue := h.createVenue(t, venueFixture{Name: "Kadıköy Sahne"})
	setlist := h.createSetlist(t, setlistFixture{Name: "the set"})

	show := h.createShow(t, showFixture{
		VenueID:   venue.GetId(),
		SetlistID: ptr(setlist.GetId()),
		Date:      "2026-03-01",
		ShowType:  setlistv1.ShowType_SHOW_TYPE_TAPING,
		SlotSec:   1200,
		Audience:  setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_50_100.Enum(),
		Notes:     ptr("  the taping  "),
	})

	// Round-trips as a civil date, not a timestamp: a 23:30 gig belongs to the
	// night it happened (spec §4.1).
	if show.GetDate() != "2026-03-01" {
		t.Errorf("date = %q", show.GetDate())
	}
	if show.GetSetlistId() != setlist.GetId() {
		t.Errorf("setlist_id = %q", show.GetSetlistId())
	}
	if show.GetShowType() != setlistv1.ShowType_SHOW_TYPE_TAPING {
		t.Errorf("show_type = %v", show.GetShowType())
	}
	if show.GetAudienceSizeBucket() != setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_50_100 {
		t.Errorf("audience = %v", show.GetAudienceSizeBucket())
	}
	if show.GetNotes() != "the taping" {
		t.Errorf("notes = %q, want them trimmed", show.GetNotes())
	}
}

func TestCreateShow_WithoutASetlist(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show := h.createShow(t, showFixture{})

	// Unset, not present-and-empty: the setlist is attached any time before
	// logging (spec §4.1), so "not yet" has to be expressible.
	if show.SetlistId != nil {
		t.Errorf("setlist_id = %q, want it unset", show.GetSetlistId())
	}
	if show.AudienceSizeBucket != nil {
		t.Errorf("audience = %v, want it unset", show.GetAudienceSizeBucket())
	}
}

func TestCreateShow_Rejects(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	venue := h.createVenue(t, venueFixture{})

	tests := []struct {
		name  string
		req   *setlistv1.CreateShowRequest
		code  connect.Code
		field string
	}{
		{
			name: "unknown venue",
			req: &setlistv1.CreateShowRequest{
				VenueId: "01950000-0000-7000-8000-0000000000aa", Date: "2026-03-01",
				ShowType: setlistv1.ShowType_SHOW_TYPE_LINEUP,
			},
			code: connect.CodeNotFound, field: "venue_id",
		},
		{
			name: "unknown setlist",
			req: &setlistv1.CreateShowRequest{
				VenueId: venue.GetId(), SetlistId: ptr("01950000-0000-7000-8000-0000000000bb"),
				Date: "2026-03-01", ShowType: setlistv1.ShowType_SHOW_TYPE_LINEUP,
			},
			code: connect.CodeNotFound, field: "setlist_id",
		},
		{
			// The leap-year-aware CEL rule: 2026 is not a leap year, so this
			// is a calendar-impossible date and must fail as invalid_argument
			// rather than surfacing from the DATE column.
			name: "29 February in a non-leap year",
			req: &setlistv1.CreateShowRequest{
				VenueId: venue.GetId(), Date: "2026-02-29",
				ShowType: setlistv1.ShowType_SHOW_TYPE_LINEUP,
			},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "the 31st of a 30-day month",
			req: &setlistv1.CreateShowRequest{
				VenueId: venue.GetId(), Date: "2026-04-31",
				ShowType: setlistv1.ShowType_SHOW_TYPE_LINEUP,
			},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "a timestamp where a civil date belongs",
			req: &setlistv1.CreateShowRequest{
				VenueId: venue.GetId(), Date: "2026-03-01T20:00:00Z",
				ShowType: setlistv1.ShowType_SHOW_TYPE_LINEUP,
			},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "unspecified show type",
			req: &setlistv1.CreateShowRequest{
				VenueId: venue.GetId(), Date: "2026-03-01",
			},
			code: connect.CodeInvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := h.Shows.CreateShow(h.Ctx(t), connect.NewRequest(tt.req))
			wantCode(t, err, tt.code, tt.field)
		})
	}
}

// 29 February 2024 is real. The rejection table above pins the negative side;
// this stops the CEL rule being "reject every 29 February".
func TestCreateShow_AcceptsARealLeapDay(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show := h.createShow(t, showFixture{Date: "2024-02-29"})
	if show.GetDate() != "2024-02-29" {
		t.Errorf("date = %q, want 2024-02-29", show.GetDate())
	}
}

func TestGetShow_NotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	_, err := h.Shows.GetShow(h.Ctx(t), connect.NewRequest(&setlistv1.GetShowRequest{
		ShowId: "01950000-0000-7000-8000-0000000000aa",
	}))
	wantCode(t, err, connect.CodeNotFound, "show_id")
}

// Reverse chronological, with id breaking a same-date tie — two sets in one
// night is the normal case, so date alone is not a total order.
func TestListShows_OrderAndPaging(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	venue := h.createVenue(t, venueFixture{})
	dates := []string{"2026-01-05", "2026-03-01", "2026-03-01", "2025-12-31", "2026-02-14"}
	for _, date := range dates {
		h.createShow(t, showFixture{VenueID: venue.GetId(), Date: date})
	}

	var got []string
	seen := map[string]bool{}
	token := ""
	for pages := 0; ; pages++ {
		if pages > 10 {
			t.Fatal("ListShows did not terminate")
		}
		resp, err := h.Shows.ListShows(h.Ctx(t), connect.NewRequest(&setlistv1.ListShowsRequest{
			PageSize: 2, PageToken: token,
		}))
		if err != nil {
			t.Fatalf("ListShows: %v", err)
		}
		for _, show := range resp.Msg.GetShows() {
			if seen[show.GetId()] {
				t.Errorf("show %s appeared twice across pages", show.GetId())
			}
			seen[show.GetId()] = true
			got = append(got, show.GetDate())
		}
		token = resp.Msg.GetNextPageToken()
		if token == "" {
			break
		}
	}

	want := []string{"2026-03-01", "2026-03-01", "2026-02-14", "2026-01-05", "2025-12-31"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("paged dates (-want +got):\n%s", diff)
	}
}

func TestListShows_Filters(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	kadikoy := h.createVenue(t, venueFixture{Name: "Kadıköy"})
	ankara := h.createVenue(t, venueFixture{Name: "Ankara"})

	h.createShow(t, showFixture{VenueID: kadikoy.GetId(), Date: "2026-01-10"})
	h.createShow(t, showFixture{VenueID: kadikoy.GetId(), Date: "2026-03-10"})
	h.createShow(t, showFixture{VenueID: ankara.GetId(), Date: "2026-02-10"})

	tests := []struct {
		name string
		req  *setlistv1.ListShowsRequest
		want []string
	}{
		{
			name: "by venue",
			req:  &setlistv1.ListShowsRequest{VenueId: ptr(kadikoy.GetId())},
			want: []string{"2026-03-10", "2026-01-10"},
		},
		{
			name: "inclusive lower bound",
			req:  &setlistv1.ListShowsRequest{FromDate: ptr("2026-02-10")},
			want: []string{"2026-03-10", "2026-02-10"},
		},
		{
			name: "inclusive upper bound",
			req:  &setlistv1.ListShowsRequest{ToDate: ptr("2026-02-10")},
			want: []string{"2026-02-10", "2026-01-10"},
		},
		{
			name: "both bounds",
			req: &setlistv1.ListShowsRequest{
				FromDate: ptr("2026-01-01"), ToDate: ptr("2026-02-28"),
			},
			want: []string{"2026-02-10", "2026-01-10"},
		},
		{
			// Accepted and empty, not rejected: a date picker whose two halves
			// cannot move independently is worse than an empty page.
			name: "inverted range",
			req: &setlistv1.ListShowsRequest{
				FromDate: ptr("2026-03-01"), ToDate: ptr("2026-01-01"),
			},
			want: nil,
		},
		{
			name: "venue and range together",
			req: &setlistv1.ListShowsRequest{
				VenueId: ptr(kadikoy.GetId()), FromDate: ptr("2026-02-01"),
			},
			want: []string{"2026-03-10"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, err := h.Shows.ListShows(h.Ctx(t), connect.NewRequest(tt.req))
			if err != nil {
				t.Fatalf("ListShows: %v", err)
			}
			var got []string
			for _, show := range resp.Msg.GetShows() {
				got = append(got, show.GetDate())
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("dates (-want +got):\n%s", diff)
			}
		})
	}
}

func TestUpdateShow(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show := h.createShow(t, showFixture{
		Date:     "2026-03-01",
		Audience: setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_20_50.Enum(),
		Notes:    ptr("the old note"),
	})

	// Partial: only the date moves.
	updated, err := h.Shows.UpdateShow(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateShowRequest{
		ShowId: show.GetId(), Date: ptr("2026-03-02"),
	}))
	if err != nil {
		t.Fatalf("UpdateShow: %v", err)
	}
	got := updated.Msg.GetShow()
	if got.GetDate() != "2026-03-02" {
		t.Errorf("date = %q", got.GetDate())
	}
	if got.GetNotes() != "the old note" {
		t.Errorf("notes = %q, want them untouched", got.GetNotes())
	}
	if got.GetAudienceSizeBucket() != setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_20_50 {
		t.Errorf("audience = %v, want it untouched", got.GetAudienceSizeBucket())
	}

	// UNSPECIFIED clears the bucket and an empty string clears the notes
	// (show.proto) — both distinct from omitting the field, as above proved.
	cleared, err := h.Shows.UpdateShow(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateShowRequest{
		ShowId:             show.GetId(),
		AudienceSizeBucket: setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_UNSPECIFIED.Enum(),
		Notes:              ptr(""),
	}))
	if err != nil {
		t.Fatalf("UpdateShow clearing: %v", err)
	}
	if cleared.Msg.GetShow().AudienceSizeBucket != nil {
		t.Errorf("audience = %v, want it cleared", cleared.Msg.GetShow().GetAudienceSizeBucket())
	}
	if cleared.Msg.GetShow().Notes != nil {
		t.Errorf("notes = %q, want them cleared", cleared.Msg.GetShow().GetNotes())
	}
}

func TestUpdateShow_NotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	_, err := h.Shows.UpdateShow(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateShowRequest{
		ShowId: "01950000-0000-7000-8000-0000000000aa", Date: ptr("2026-03-01"),
	}))
	wantCode(t, err, connect.CodeNotFound, "show_id")
}

// The heart of §6.5: entries list performed bits only, and every setlist
// member absent from them is recorded as cut — derived server-side, never
// sent. In the UI this is an untapped row.
func TestLogShow_DerivesCutForUntappedBits(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 4)

	// Bits 1 and 3 performed; 2 and 4 never tapped.
	got, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1", []*setlistv1.LogEntry{
		entry(bitIDs[0], setlistv1.Outcome_OUTCOME_KILLED),
		entry(bitIDs[2], setlistv1.Outcome_OUTCOME_SOFT),
	})
	if err != nil {
		t.Fatalf("LogShow: %v", err)
	}

	type row struct {
		Position int32
		Outcome  setlistv1.Outcome
	}
	var rows []row
	for _, p := range got.GetPerformances() {
		rows = append(rows, row{Position: p.GetPosition(), Outcome: p.GetOutcome()})
	}

	// Position is the SETLIST position, cut rows included — not a rank among
	// the performed ones.
	want := []row{
		{Position: 1, Outcome: setlistv1.Outcome_OUTCOME_KILLED},
		{Position: 2, Outcome: setlistv1.Outcome_OUTCOME_CUT},
		{Position: 3, Outcome: setlistv1.Outcome_OUTCOME_SOFT},
		{Position: 4, Outcome: setlistv1.Outcome_OUTCOME_CUT},
	}
	if diff := cmp.Diff(want, rows); diff != "" {
		t.Errorf("performances (-want +got):\n%s", diff)
	}
}

// The client never sends bit_version_id; the server reads each bit's current
// version at log time. A stale client cannot attribute a performance to the
// wrong version, and a later rewrite cannot retroactively move an old one.
func TestLogShow_SnapshotsTheVersionServerSide(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 1)

	before, err := h.Bits.GetBit(h.Ctx(t), connect.NewRequest(&setlistv1.GetBitRequest{
		BitId: bitIDs[0],
	}))
	if err != nil {
		t.Fatalf("GetBit: %v", err)
	}
	wantVersion := before.Msg.GetBit().GetCurrentVersionId()

	logged, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1",
		[]*setlistv1.LogEntry{entry(bitIDs[0], setlistv1.Outcome_OUTCOME_WORKED)})
	if err != nil {
		t.Fatalf("LogShow: %v", err)
	}
	if got := logged.GetPerformances()[0].GetBitVersionId(); got != wantVersion {
		t.Errorf("bit_version_id = %q, want the version current at log time %q", got, wantVersion)
	}

	// Rewriting the bit afterwards must not move the recorded performance.
	if _, err := h.Bits.CreateBitVersion(h.Ctx(t), connect.NewRequest(&setlistv1.CreateBitVersionRequest{
		BitId: bitIDs[0], Body: "a rewrite",
	})); err != nil {
		t.Fatalf("CreateBitVersion: %v", err)
	}

	replay, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1", nil)
	if err != nil {
		t.Fatalf("LogShow replay: %v", err)
	}
	if got := replay.GetPerformances()[0].GetBitVersionId(); got != wantVersion {
		t.Errorf("after a rewrite bit_version_id = %q, want the snapshot %q", got, wantVersion)
	}
}

// Material gets inserted on the fly. Off-setlist bits are accepted and take
// positions after the setlist's, in entry order.
func TestLogShow_OffSetlistBitsAppend(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 2)
	extra := h.createBit(t, bitFixture{Title: "the ad lib"})
	another := h.createBit(t, bitFixture{Title: "the second ad lib"})

	got, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1", []*setlistv1.LogEntry{
		// Deliberately not in setlist order, and the off-setlist pair
		// deliberately not last in the request.
		entry(another.GetId(), setlistv1.Outcome_OUTCOME_DIED),
		entry(bitIDs[1], setlistv1.Outcome_OUTCOME_WORKED),
		entry(extra.GetId(), setlistv1.Outcome_OUTCOME_KILLED),
	})
	if err != nil {
		t.Fatalf("LogShow: %v", err)
	}

	type row struct {
		Position int32
		BitID    string
		Outcome  setlistv1.Outcome
	}
	var rows []row
	for _, p := range got.GetPerformances() {
		rows = append(rows, row{p.GetPosition(), p.GetBitId(), p.GetOutcome()})
	}

	want := []row{
		// Setlist members keep their setlist positions regardless of the order
		// the entries arrived in.
		{1, bitIDs[0], setlistv1.Outcome_OUTCOME_CUT},
		{2, bitIDs[1], setlistv1.Outcome_OUTCOME_WORKED},
		// Then the off-setlist bits, in ENTRY order.
		{3, another.GetId(), setlistv1.Outcome_OUTCOME_DIED},
		{4, extra.GetId(), setlistv1.Outcome_OUTCOME_KILLED},
	}
	if diff := cmp.Diff(want, rows); diff != "" {
		t.Errorf("performances (-want +got):\n%s", diff)
	}
}

// One log per show. The same key is a retry of a submission that landed and
// replays it; any other key is the second-log case. That distinction is what
// makes the phone's retry queue safe (spec §7.2).
func TestLogShow_Idempotency(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 2)
	entries := []*setlistv1.LogEntry{entry(bitIDs[0], setlistv1.Outcome_OUTCOME_KILLED)}

	first, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1", entries)
	if err != nil {
		t.Fatalf("LogShow: %v", err)
	}

	// Same key: a replay, byte-for-byte the same rows — including the ids,
	// which proves nothing was re-inserted.
	replay, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1", entries)
	if err != nil {
		t.Fatalf("LogShow retry: %v", err)
	}
	if diff := cmp.Diff(ids(first.GetPerformances()), ids(replay.GetPerformances())); diff != "" {
		t.Errorf("retry produced different rows (-first +replay):\n%s", diff)
	}

	// A replay must be honoured even when the entries differ: the phone is
	// retrying a request it never got an answer to, and the stored log wins.
	changed, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1",
		[]*setlistv1.LogEntry{entry(bitIDs[1], setlistv1.Outcome_OUTCOME_DIED)})
	if err != nil {
		t.Fatalf("LogShow retry with different entries: %v", err)
	}
	if diff := cmp.Diff(ids(first.GetPerformances()), ids(changed.GetPerformances())); diff != "" {
		t.Errorf("a replay rewrote the log (-first +replay):\n%s", diff)
	}

	// A different key is a second log, which v1 refuses.
	_, err = h.logShow(t, show.GetId(), show.GetSetlistId(), "key-2", entries)
	wantCode(t, err, connect.CodeFailedPrecondition, "show_id")
}

func ids(performances []*setlistv1.Performance) []string {
	out := make([]string, 0, len(performances))
	for _, p := range performances {
		out = append(out, p.GetId())
	}
	return out
}

// Eight retries of one submission arriving at once. Exactly one writes; the
// rest replay it. Nothing may 500, and the log must not be duplicated.
func TestLogShow_ConcurrentRetriesOfOneSubmission(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 3)
	entries := []*setlistv1.LogEntry{entry(bitIDs[0], setlistv1.Outcome_OUTCOME_KILLED)}

	const attempts = 8
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		results [][]string
		errs    []error
	)
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "the-one-key", entries)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				return
			}
			results = append(results, ids(resp.GetPerformances()))
		}()
	}
	wg.Wait()

	if len(errs) > 0 {
		t.Fatalf("%d of %d retries failed; the first: %v", len(errs), attempts, errs[0])
	}
	// Every one of them saw the same log.
	for i, got := range results {
		if diff := cmp.Diff(results[0], got); diff != "" {
			t.Errorf("retry %d saw a different log (-first +got):\n%s", i, diff)
		}
	}
	if len(results[0]) != 3 {
		t.Errorf("logged %d performances, want 3 (one per setlist bit)", len(results[0]))
	}
}

// The setlist actually performed overrides the one attached at creation
// (spec §4.1) — you planned one set and did another.
func TestLogShow_SavesTheSetlistOverrideBack(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, _ := h.aLoggableShow(t, 2)

	other := h.createSetlist(t, setlistFixture{Name: "what actually happened"})
	bit := h.createBit(t, bitFixture{Title: "the one bit"})
	if _, err := h.reorder(t, other.GetId(), other.GetVersion(), []string{bit.GetId()}); err != nil {
		t.Fatalf("reorder: %v", err)
	}

	got, err := h.logShow(t, show.GetId(), other.GetId(), "key-1",
		[]*setlistv1.LogEntry{entry(bit.GetId(), setlistv1.Outcome_OUTCOME_WORKED)})
	if err != nil {
		t.Fatalf("LogShow: %v", err)
	}
	if got.GetShow().GetSetlistId() != other.GetId() {
		t.Errorf("setlist_id = %q, want the performed setlist %q",
			got.GetShow().GetSetlistId(), other.GetId())
	}

	// And it is persisted, not just echoed.
	reread, err := h.Shows.GetShow(h.Ctx(t), connect.NewRequest(&setlistv1.GetShowRequest{
		ShowId: show.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetShow: %v", err)
	}
	if reread.Msg.GetShow().GetSetlistId() != other.GetId() {
		t.Errorf("after re-reading, setlist_id = %q", reread.Msg.GetShow().GetSetlistId())
	}
}

func TestLogShow_Rejects(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 2)

	tests := []struct {
		name  string
		req   *setlistv1.LogShowRequest
		code  connect.Code
		field string
	}{
		{
			name: "unknown show",
			req: &setlistv1.LogShowRequest{
				ShowId: "01950000-0000-7000-8000-0000000000aa",
				SetlistId: show.GetSetlistId(), IdempotencyKey: "k",
			},
			code: connect.CodeNotFound, field: "show_id",
		},
		{
			name: "unknown setlist",
			req: &setlistv1.LogShowRequest{
				ShowId: show.GetId(), SetlistId: "01950000-0000-7000-8000-0000000000bb",
				IdempotencyKey: "k",
			},
			code: connect.CodeNotFound, field: "setlist_id",
		},
		{
			name: "an entry naming a bit that does not exist",
			req: &setlistv1.LogShowRequest{
				ShowId: show.GetId(), SetlistId: show.GetSetlistId(), IdempotencyKey: "k",
				Entries: []*setlistv1.LogEntry{
					entry(bitIDs[0], setlistv1.Outcome_OUTCOME_KILLED),
					entry("01950000-0000-7000-8000-0000000000cc", setlistv1.Outcome_OUTCOME_DIED),
				},
			},
			code: connect.CodeInvalidArgument, field: "entries[1].bit_id",
		},
		{
			// CUT is derived, never sent — the proto's not_in rejects it
			// before the handler, so this carries buf.validate.Violations.
			name: "an entry claiming CUT",
			req: &setlistv1.LogShowRequest{
				ShowId: show.GetId(), SetlistId: show.GetSetlistId(), IdempotencyKey: "k",
				Entries: []*setlistv1.LogEntry{entry(bitIDs[0], setlistv1.Outcome_OUTCOME_CUT)},
			},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "an entry with an unspecified outcome",
			req: &setlistv1.LogShowRequest{
				ShowId: show.GetId(), SetlistId: show.GetSetlistId(), IdempotencyKey: "k",
				Entries: []*setlistv1.LogEntry{entry(bitIDs[0], setlistv1.Outcome_OUTCOME_UNSPECIFIED)},
			},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "the same bit twice",
			req: &setlistv1.LogShowRequest{
				ShowId: show.GetId(), SetlistId: show.GetSetlistId(), IdempotencyKey: "k",
				Entries: []*setlistv1.LogEntry{
					entry(bitIDs[0], setlistv1.Outcome_OUTCOME_KILLED),
					entry(bitIDs[0], setlistv1.Outcome_OUTCOME_DIED),
				},
			},
			code: connect.CodeInvalidArgument,
		},
		{
			// LogShow is the one RPC where the key is required (spec §6.1).
			name: "no idempotency key",
			req: &setlistv1.LogShowRequest{
				ShowId: show.GetId(), SetlistId: show.GetSetlistId(),
			},
			code: connect.CodeInvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := h.Shows.LogShow(h.Ctx(t), connect.NewRequest(tt.req))
			wantCode(t, err, tt.code, tt.field)
		})
	}
}

// An empty set is a real outcome: you were bumped, or you walked. Every
// setlist member goes down as cut.
func TestLogShow_NothingPerformed(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, _ := h.aLoggableShow(t, 3)

	got, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1", nil)
	if err != nil {
		t.Fatalf("LogShow: %v", err)
	}
	if len(got.GetPerformances()) != 3 {
		t.Fatalf("logged %d rows, want 3", len(got.GetPerformances()))
	}
	for _, p := range got.GetPerformances() {
		if p.GetOutcome() != setlistv1.Outcome_OUTCOME_CUT {
			t.Errorf("position %d outcome = %v, want CUT", p.GetPosition(), p.GetOutcome())
		}
	}
}

// An archived bit on a setlist still gets logged: archival hides a bit from
// the library and the picker, it does not remove it from a set (spec §4.1).
func TestLogShow_ArchivedBitStillLogs(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 2)
	if _, err := h.Bits.ArchiveBit(h.Ctx(t), connect.NewRequest(&setlistv1.ArchiveBitRequest{
		BitId: bitIDs[0],
	})); err != nil {
		t.Fatalf("ArchiveBit: %v", err)
	}

	got, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1",
		[]*setlistv1.LogEntry{entry(bitIDs[0], setlistv1.Outcome_OUTCOME_WORKED)})
	if err != nil {
		t.Fatalf("LogShow: %v", err)
	}
	if len(got.GetPerformances()) != 2 {
		t.Fatalf("logged %d rows, want 2", len(got.GetPerformances()))
	}
	if got.GetPerformances()[0].GetOutcome() != setlistv1.Outcome_OUTCOME_WORKED {
		t.Errorf("archived bit outcome = %v", got.GetPerformances()[0].GetOutcome())
	}
}

// Show.logged is what the shows list reads, and it has to flip on the same
// call that writes the log — a set logged from the parking lot that still
// reads "not logged" back at the flat is indistinguishable from one that
// never saved.
func TestGetShow_LoggedFlagAndTheLogItself(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 3)

	before, err := h.Shows.GetShow(h.Ctx(t), connect.NewRequest(&setlistv1.GetShowRequest{
		ShowId: show.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetShow before: %v", err)
	}
	if before.Msg.GetShow().GetLogged() {
		t.Error("show reads logged before anything was logged")
	}
	if n := len(before.Msg.GetPerformances()); n != 0 {
		t.Errorf("unlogged show carries %d performances, want 0", n)
	}
	if n := len(before.Msg.GetBits()); n != 0 {
		t.Errorf("unlogged show carries %d bits, want 0", n)
	}

	if _, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1",
		[]*setlistv1.LogEntry{entry(bitIDs[1], setlistv1.Outcome_OUTCOME_KILLED)}); err != nil {
		t.Fatalf("LogShow: %v", err)
	}

	after, err := h.Shows.GetShow(h.Ctx(t), connect.NewRequest(&setlistv1.GetShowRequest{
		ShowId: show.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetShow after: %v", err)
	}
	if !after.Msg.GetShow().GetLogged() {
		t.Error("show reads not logged after LogShow")
	}

	// The whole log comes back, cut rows included and in position order.
	type row struct {
		Position int32
		Outcome  setlistv1.Outcome
	}
	var rows []row
	for _, p := range after.Msg.GetPerformances() {
		rows = append(rows, row{Position: p.GetPosition(), Outcome: p.GetOutcome()})
	}
	want := []row{
		{Position: 1, Outcome: setlistv1.Outcome_OUTCOME_CUT},
		{Position: 2, Outcome: setlistv1.Outcome_OUTCOME_KILLED},
		{Position: 3, Outcome: setlistv1.Outcome_OUTCOME_CUT},
	}
	if diff := cmp.Diff(want, rows); diff != "" {
		t.Errorf("performances (-want +got):\n%s", diff)
	}

	// Every bit the log names travels with it, so the screen renders titles
	// without a second call.
	got := make(map[string]string, len(after.Msg.GetBits()))
	for _, bit := range after.Msg.GetBits() {
		got[bit.GetId()] = bit.GetTitle()
	}
	if len(got) != len(bitIDs) {
		t.Fatalf("log carries %d bits, want %d", len(got), len(bitIDs))
	}
	for i, bitID := range bitIDs {
		if title := got[bitID]; title != fmt.Sprintf("bit %d", i+1) {
			t.Errorf("bit %s came back as %q", bitID, title)
		}
	}
}

// The log outlives the library: a bit archived after the night it was
// performed still has to render its title on that show's record.
func TestGetShow_LogCarriesArchivedBits(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 2)
	if _, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1",
		[]*setlistv1.LogEntry{entry(bitIDs[0], setlistv1.Outcome_OUTCOME_WORKED)}); err != nil {
		t.Fatalf("LogShow: %v", err)
	}
	if _, err := h.Bits.ArchiveBit(h.Ctx(t), connect.NewRequest(&setlistv1.ArchiveBitRequest{
		BitId: bitIDs[0],
	})); err != nil {
		t.Fatalf("ArchiveBit: %v", err)
	}

	got, err := h.Shows.GetShow(h.Ctx(t), connect.NewRequest(&setlistv1.GetShowRequest{
		ShowId: show.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetShow: %v", err)
	}
	if n := len(got.Msg.GetBits()); n != 2 {
		t.Fatalf("log carries %d bits, want 2", n)
	}
	for _, bit := range got.Msg.GetBits() {
		if bit.GetTitle() == "" {
			t.Errorf("bit %s came back with no title", bit.GetId())
		}
	}
}

// A show on the books is a plan, and a plan can be wrong — a mistyped date, a
// booking that fell through. Deleting one takes it off the books entirely.
func TestDeleteShow(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show := h.createShow(t, showFixture{})

	if _, err := h.Shows.DeleteShow(h.Ctx(t), connect.NewRequest(&setlistv1.DeleteShowRequest{
		ShowId: show.GetId(),
	})); err != nil {
		t.Fatalf("DeleteShow: %v", err)
	}

	_, err := h.Shows.GetShow(h.Ctx(t), connect.NewRequest(&setlistv1.GetShowRequest{
		ShowId: show.GetId(),
	}))
	wantCode(t, err, connect.CodeNotFound, "show_id")
}

// Deleting a show that was never on the books is not_found, not a silent
// success: a delete that answers OK for an id nobody recognises hides typos.
func TestDeleteShow_NotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	_, err := h.Shows.DeleteShow(h.Ctx(t), connect.NewRequest(&setlistv1.DeleteShowRequest{
		ShowId: "01950000-0000-7000-8000-0000000000aa",
	}))
	wantCode(t, err, connect.CodeNotFound, "show_id")
}

// The line DeleteShow stops at: a logged show is the record of a night, and
// v1 cannot write that record a second time (spec §6.5).
func TestDeleteShow_RefusesALoggedShow(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, bitIDs := h.aLoggableShow(t, 2)
	if _, err := h.logShow(t, show.GetId(), show.GetSetlistId(), "key-1",
		[]*setlistv1.LogEntry{entry(bitIDs[0], setlistv1.Outcome_OUTCOME_KILLED)}); err != nil {
		t.Fatalf("LogShow: %v", err)
	}

	_, err := h.Shows.DeleteShow(h.Ctx(t), connect.NewRequest(&setlistv1.DeleteShowRequest{
		ShowId: show.GetId(),
	}))
	wantCode(t, err, connect.CodeFailedPrecondition, "show_id")

	// Still there, log and all.
	got, err := h.Shows.GetShow(h.Ctx(t), connect.NewRequest(&setlistv1.GetShowRequest{
		ShowId: show.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetShow after refused delete: %v", err)
	}
	if !got.Msg.GetShow().GetLogged() {
		t.Error("show lost its logged flag")
	}
	if n := len(got.Msg.GetPerformances()); n != 2 {
		t.Errorf("log has %d rows after a refused delete, want 2", n)
	}
}

// Deleting the show a setlist was planned for leaves the setlist alone: the
// two are separate objects and the set may be walked on again tomorrow.
func TestDeleteShow_LeavesTheSetlistAlone(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	show, _ := h.aLoggableShow(t, 2)

	if _, err := h.Shows.DeleteShow(h.Ctx(t), connect.NewRequest(&setlistv1.DeleteShowRequest{
		ShowId: show.GetId(),
	})); err != nil {
		t.Fatalf("DeleteShow: %v", err)
	}

	if _, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: show.GetSetlistId(),
	})); err != nil {
		t.Fatalf("GetSetlist after deleting its show: %v", err)
	}
}
