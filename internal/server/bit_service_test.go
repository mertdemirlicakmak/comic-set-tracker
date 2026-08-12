package server_test

import (
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// bitFixture is the create-a-bit helper's input. Zero values are filled in
// with something plausible so a test names only what it cares about.
type bitFixture struct {
	Title       string
	Premise     *string
	Body        string
	DurationSec int32
	TagIDs      []string
	At          *time.Time
}

func (h *harness) createBit(t *testing.T, f bitFixture) *setlistv1.Bit {
	t.Helper()

	if f.Title == "" {
		f.Title = "a bit"
	}
	if f.Body == "" {
		f.Body = "the body"
	}
	if f.DurationSec == 0 {
		f.DurationSec = 180
	}

	ctx := h.Ctx(t)
	if f.At != nil {
		ctx = h.At(t, *f.At)
	}

	resp, err := h.Bits.CreateBit(ctx, connect.NewRequest(&setlistv1.CreateBitRequest{
		Title:                f.Title,
		Premise:              f.Premise,
		Body:                 f.Body,
		EstimatedDurationSec: f.DurationSec,
		TagIds:               f.TagIDs,
	}))
	if err != nil {
		t.Fatalf("CreateBit(%q): %v", f.Title, err)
	}
	return resp.Msg.GetBit()
}

func ptr[T any](v T) *T { return &v }

func TestCreateBit(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	work := h.createTag(t, "work")
	aile := h.createTag(t, "Aile")

	// Tags passed newest-first to prove the response is re-ordered.
	bit := h.createBit(t, bitFixture{
		Title:       "  the opener  ",
		Premise:     ptr("what airports do to people"),
		Body:        "line one\nline two",
		DurationSec: 300,
		TagIDs:      []string{work.GetId(), aile.GetId()},
	})

	if bit.GetTitle() != "the opener" {
		t.Errorf("title = %q, want it trimmed to %q", bit.GetTitle(), "the opener")
	}
	// Spec §4.1: the create form captures material, it does not classify it.
	if bit.GetStatus() != setlistv1.BitStatus_BIT_STATUS_DRAFT {
		t.Errorf("status = %v, want DRAFT", bit.GetStatus())
	}
	if bit.GetArchivedAt() != nil {
		t.Errorf("archived_at = %v, want unset", bit.GetArchivedAt())
	}
	if got := bit.GetCreatedAt().AsTime(); !got.Equal(h.Now) {
		t.Errorf("created_at = %s, want %s", got, h.Now)
	}
	assertTagNames(t, bit.GetTags(), []string{"Aile", "work"})

	// CreateBit creates BitVersion 1 (spec §6.2) — the create-with-body flow
	// is one RPC, not two.
	got, err := h.Bits.GetBit(h.Ctx(t), connect.NewRequest(&setlistv1.GetBitRequest{
		BitId: bit.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetBit: %v", err)
	}
	version := got.Msg.GetCurrentVersion()
	if version.GetVersionNumber() != 1 {
		t.Errorf("version_number = %d, want 1", version.GetVersionNumber())
	}
	if version.GetBody() != "line one\nline two" {
		t.Errorf("body = %q, want the created body", version.GetBody())
	}
	if version.GetId() != bit.GetCurrentVersionId() {
		t.Errorf("current_version_id = %q, want the embedded version's id %q",
			bit.GetCurrentVersionId(), version.GetId())
	}
	if version.Note != nil {
		t.Errorf("note = %q, want unset on version 1", version.GetNote())
	}
}

// TestCreateBit_PremisePresence pins spec §6.6: an optional text field that
// arrives present-but-empty comes back UNSET, never as a present empty string.
func TestCreateBit_PremisePresence(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	tests := []struct {
		name string
		send *string
		want *string
	}{
		{name: "absent", send: nil, want: nil},
		{name: "present but empty", send: ptr(""), want: nil},
		{name: "whitespace only", send: ptr("   "), want: nil},
		{name: "trimmed", send: ptr("  a premise  "), want: ptr("a premise")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bit := h.createBit(t, bitFixture{Title: "premise " + tt.name, Premise: tt.send})
			if diff := cmp.Diff(tt.want, bit.Premise); diff != "" {
				t.Errorf("premise mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCreateBit_BlankTitle(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	// protovalidate's min_len 1 passes "   ", so this is the handler's check
	// and it carries a setlist.v1.ErrorDetail.
	_, err := h.Bits.CreateBit(h.Ctx(t), connect.NewRequest(&setlistv1.CreateBitRequest{
		Title: "   ", Body: "x", EstimatedDurationSec: 60,
	}))
	wantCode(t, err, connect.CodeInvalidArgument, "title")
}

// TestCreateBit_UnknownTag pins both halves of spec §6.2's rule: the code is
// invalid_argument with an INDEXED field path, and because tags are resolved
// before any write, the failed call leaves nothing behind.
func TestCreateBit_UnknownTag(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	real1 := h.createTag(t, "real one")
	real2 := h.createTag(t, "real two")
	missing := "01950000-0000-7000-8000-000000000009"

	_, err := h.Bits.CreateBit(h.Ctx(t), connect.NewRequest(&setlistv1.CreateBitRequest{
		Title: "doomed", Body: "x", EstimatedDurationSec: 60,
		TagIds: []string{real1.GetId(), missing, real2.GetId()},
	}))
	wantCode(t, err, connect.CodeInvalidArgument, "tag_ids[1]")

	list, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{}))
	if err != nil {
		t.Fatalf("ListBits: %v", err)
	}
	if len(list.Msg.GetBits()) != 0 {
		t.Errorf("ListBits returned %d bits, want 0 — the failed create rolled back",
			len(list.Msg.GetBits()))
	}
}

// TestCreateBit_Concurrent guards against a serialization fix that is too
// coarse: eight different bits must all be creatable at once.
func TestCreateBit_Concurrent(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := h.Bits.CreateBit(h.Ctx(t), connect.NewRequest(&setlistv1.CreateBitRequest{
				Title: "concurrent", Body: "x", EstimatedDurationSec: 60,
			}))
			errs[i] = err
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("concurrent CreateBit %d: %v", i, err)
		}
	}
}

func TestGetBit_NotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	_, err := h.Bits.GetBit(h.Ctx(t), connect.NewRequest(&setlistv1.GetBitRequest{
		BitId: "01950000-0000-7000-8000-00000000000f",
	}))
	wantCode(t, err, connect.CodeNotFound, "bit_id")
}

// TestListBits_OrderIsInsertionNotCreatedAt pins spec §6.6's id DESC ordering
// against the obvious-looking created_at DESC. The clock is rewound between
// the two creates, so the two orderings disagree.
func TestListBits_OrderIsInsertionNotCreatedAt(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.createBit(t, bitFixture{Title: "stamped 2031", At: ptr(time.Date(2031, 1, 1, 20, 0, 0, 0, time.UTC))})
	h.createBit(t, bitFixture{Title: "stamped 2020", At: ptr(time.Date(2020, 1, 1, 20, 0, 0, 0, time.UTC))})

	resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{}))
	if err != nil {
		t.Fatalf("ListBits: %v", err)
	}
	assertBitTitles(t, resp.Msg.GetBits(), []string{"stamped 2020", "stamped 2031"})
}

// TestListBits_OrderingIsTotal pins that the order survives a frozen clock:
// five bits created at the same instant still come back in a stable, exact
// order, because the key is the UUIDv7 id and not created_at.
func TestListBits_OrderingIsTotal(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	titles := []string{"one", "two", "three", "four", "five"}
	for _, title := range titles {
		h.createBit(t, bitFixture{Title: title})
	}
	want := []string{"five", "four", "three", "two", "one"}

	for attempt := range 3 {
		resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{}))
		if err != nil {
			t.Fatalf("ListBits attempt %d: %v", attempt, err)
		}
		assertBitTitles(t, resp.Msg.GetBits(), want)
	}
}

// TestListBits_HydratesTagsPerBit is where a batch join cross-contaminates
// rows if the grouping is wrong.
func TestListBits_HydratesTagsPerBit(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	x := h.createTag(t, "x")
	y := h.createTag(t, "y")

	h.createBit(t, bitFixture{Title: "both", TagIDs: []string{x.GetId(), y.GetId()}})
	h.createBit(t, bitFixture{Title: "one", TagIDs: []string{x.GetId()}})
	h.createBit(t, bitFixture{Title: "none"})

	resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{}))
	if err != nil {
		t.Fatalf("ListBits: %v", err)
	}

	want := map[string][]string{
		"both": {"x", "y"},
		"one":  {"x"},
		"none": {},
	}
	for _, bit := range resp.Msg.GetBits() {
		assertTagNames(t, bit.GetTags(), want[bit.GetTitle()])
	}
}

func TestListBits_Filters(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	x := h.createTag(t, "x")
	y := h.createTag(t, "y")

	both := h.createBit(t, bitFixture{Title: "both", TagIDs: []string{x.GetId(), y.GetId()}})
	h.createBit(t, bitFixture{Title: "only x", TagIDs: []string{x.GetId()}})
	retired := h.createBit(t, bitFixture{Title: "retired"})
	archived := h.createBit(t, bitFixture{Title: "archived"})

	if _, err := h.Bits.UpdateBit(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateBitRequest{
		BitId:  retired.GetId(),
		Status: setlistv1.BitStatus_BIT_STATUS_RETIRED.Enum(),
	})); err != nil {
		t.Fatalf("UpdateBit(retire): %v", err)
	}
	if _, err := h.Bits.ArchiveBit(h.Ctx(t), connect.NewRequest(&setlistv1.ArchiveBitRequest{
		BitId: archived.GetId(),
	})); err != nil {
		t.Fatalf("ArchiveBit: %v", err)
	}

	t.Run("tag filter requires ALL of the given tags", func(t *testing.T) {
		resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{
			TagIds: []string{x.GetId(), y.GetId()},
		}))
		if err != nil {
			t.Fatalf("ListBits: %v", err)
		}
		assertBitTitles(t, resp.Msg.GetBits(), []string{"both"})
		if resp.Msg.GetBits()[0].GetId() != both.GetId() {
			t.Errorf("filtered bit id = %q, want %q", resp.Msg.GetBits()[0].GetId(), both.GetId())
		}
	})

	t.Run("status filter", func(t *testing.T) {
		resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{
			Status: setlistv1.BitStatus_BIT_STATUS_RETIRED,
		}))
		if err != nil {
			t.Fatalf("ListBits: %v", err)
		}
		assertBitTitles(t, resp.Msg.GetBits(), []string{"retired"})
	})

	t.Run("unspecified status returns every status", func(t *testing.T) {
		resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{}))
		if err != nil {
			t.Fatalf("ListBits: %v", err)
		}
		// archived is hidden; retired stays visible (spec §4.1).
		assertBitTitles(t, resp.Msg.GetBits(), []string{"retired", "only x", "both"})
	})

	t.Run("archived hidden by default, shown on request", func(t *testing.T) {
		resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{
			IncludeArchived: true,
		}))
		if err != nil {
			t.Fatalf("ListBits: %v", err)
		}
		assertBitTitles(t, resp.Msg.GetBits(),
			[]string{"archived", "retired", "only x", "both"})
	})

	t.Run("unknown filter tag is invalid_argument, not an empty page", func(t *testing.T) {
		_, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{
			TagIds: []string{"01950000-0000-7000-8000-0000000000ff"},
		}))
		wantCode(t, err, connect.CodeInvalidArgument, "tag_ids[0]")
	})
}

func TestListBits_Pagination(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	x := h.createTag(t, "x")
	titles := []string{"a", "b", "c", "d", "e"}
	for _, title := range titles {
		h.createBit(t, bitFixture{Title: title, TagIDs: []string{x.GetId()}})
	}

	t.Run("walks every page with a filter applied", func(t *testing.T) {
		seen := []string{}
		token := ""
		for pages := 0; ; pages++ {
			if pages > 5 {
				t.Fatal("pagination did not terminate")
			}
			resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{
				PageSize: 2, PageToken: token, TagIds: []string{x.GetId()},
			}))
			if err != nil {
				t.Fatalf("ListBits: %v", err)
			}
			for _, bit := range resp.Msg.GetBits() {
				seen = append(seen, bit.GetTitle())
			}
			token = resp.Msg.GetNextPageToken()
			if token == "" {
				break
			}
		}
		// Reverse insertion order, no repeats, nothing skipped.
		want := []string{"e", "d", "c", "b", "a"}
		if diff := cmp.Diff(want, seen); diff != "" {
			t.Errorf("paginated titles mismatch (-want +got):\n%s", diff)
		}
	})

	// The extra-row trick must not produce a trailing empty page: asking for
	// exactly as many as exist ends the walk immediately.
	t.Run("exact page size ends the walk", func(t *testing.T) {
		resp, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{
			PageSize: 5,
		}))
		if err != nil {
			t.Fatalf("ListBits: %v", err)
		}
		if got := len(resp.Msg.GetBits()); got != 5 {
			t.Errorf("bits = %d, want 5", got)
		}
		if resp.Msg.GetNextPageToken() != "" {
			t.Errorf("next_page_token = %q, want empty", resp.Msg.GetNextPageToken())
		}
	})

	t.Run("rejects a malformed page token", func(t *testing.T) {
		_, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{
			PageToken: "%%%not-a-token%%%",
		}))
		wantCode(t, err, connect.CodeInvalidArgument, "page_token")
	})
}

func TestUpdateBit(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	x := h.createTag(t, "x")
	y := h.createTag(t, "y")

	t.Run("partial update leaves absent fields alone", func(t *testing.T) {
		bit := h.createBit(t, bitFixture{
			Title: "original", Premise: ptr("original premise"),
			DurationSec: 120, TagIDs: []string{x.GetId()},
		})

		// Only the duration is sent. Title, premise and status must survive;
		// tag_ids is a full replace and an empty list clears everything.
		resp, err := h.Bits.UpdateBit(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateBitRequest{
			BitId:                bit.GetId(),
			EstimatedDurationSec: ptr(int32(240)),
		}))
		if err != nil {
			t.Fatalf("UpdateBit: %v", err)
		}
		got := resp.Msg.GetBit()
		if got.GetTitle() != "original" {
			t.Errorf("title = %q, want it untouched", got.GetTitle())
		}
		if got.GetPremise() != "original premise" {
			t.Errorf("premise = %q, want it untouched", got.GetPremise())
		}
		if got.GetEstimatedDurationSec() != 240 {
			t.Errorf("estimated_duration_sec = %d, want 240", got.GetEstimatedDurationSec())
		}
		if got.GetStatus() != setlistv1.BitStatus_BIT_STATUS_DRAFT {
			t.Errorf("status = %v, want it untouched at DRAFT", got.GetStatus())
		}
		assertTagNames(t, got.GetTags(), nil)
	})

	t.Run("an empty premise string clears it", func(t *testing.T) {
		bit := h.createBit(t, bitFixture{Title: "clearable", Premise: ptr("goes away")})

		resp, err := h.Bits.UpdateBit(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateBitRequest{
			BitId:   bit.GetId(),
			Premise: ptr(""),
		}))
		if err != nil {
			t.Fatalf("UpdateBit: %v", err)
		}
		if resp.Msg.GetBit().Premise != nil {
			t.Errorf("premise = %q, want unset (spec §6.6)", resp.Msg.GetBit().GetPremise())
		}
	})

	t.Run("replaces the whole tag set", func(t *testing.T) {
		bit := h.createBit(t, bitFixture{Title: "retagged", TagIDs: []string{x.GetId()}})

		resp, err := h.Bits.UpdateBit(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateBitRequest{
			BitId:  bit.GetId(),
			TagIds: []string{y.GetId()},
		}))
		if err != nil {
			t.Fatalf("UpdateBit: %v", err)
		}
		assertTagNames(t, resp.Msg.GetBit().GetTags(), []string{"y"})
	})

	t.Run("does not create a version", func(t *testing.T) {
		bit := h.createBit(t, bitFixture{Title: "unversioned"})

		if _, err := h.Bits.UpdateBit(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateBitRequest{
			BitId: bit.GetId(), Title: ptr("renamed"),
		})); err != nil {
			t.Fatalf("UpdateBit: %v", err)
		}

		versions, err := h.Bits.ListBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.ListBitVersionsRequest{BitId: bit.GetId()}))
		if err != nil {
			t.Fatalf("ListBitVersions: %v", err)
		}
		if got := len(versions.Msg.GetBitVersions()); got != 1 {
			t.Errorf("versions = %d, want 1 — metadata edits never version (spec §6.2)", got)
		}
	})

	t.Run("blank title is rejected", func(t *testing.T) {
		bit := h.createBit(t, bitFixture{Title: "keeps its name"})

		_, err := h.Bits.UpdateBit(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateBitRequest{
			BitId: bit.GetId(), Title: ptr("   "),
		}))
		wantCode(t, err, connect.CodeInvalidArgument, "title")
	})

	t.Run("unknown bit is not_found", func(t *testing.T) {
		_, err := h.Bits.UpdateBit(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateBitRequest{
			BitId: "01950000-0000-7000-8000-0000000000aa", Title: ptr("ghost"),
		}))
		wantCode(t, err, connect.CodeNotFound, "bit_id")
	})
}

// TestArchivedBitStaysEditable pins spec §4.1: archival hides a bit, it does
// not freeze it. v1 has no UnarchiveBit, so a bit archived by mistake must
// still be fixable.
func TestArchivedBitStaysEditable(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "archived but live"})

	archived, err := h.Bits.ArchiveBit(h.Ctx(t), connect.NewRequest(&setlistv1.ArchiveBitRequest{
		BitId: bit.GetId(),
	}))
	if err != nil {
		t.Fatalf("ArchiveBit: %v", err)
	}
	stamp := archived.Msg.GetBit().GetArchivedAt().AsTime()
	if !stamp.Equal(h.Now) {
		t.Fatalf("archived_at = %s, want %s", stamp, h.Now)
	}

	t.Run("UpdateBit still works and preserves archived_at", func(t *testing.T) {
		resp, err := h.Bits.UpdateBit(h.At(t, h.Now.Add(time.Hour)),
			connect.NewRequest(&setlistv1.UpdateBitRequest{
				BitId: bit.GetId(), Title: ptr("renamed while archived"),
			}))
		if err != nil {
			t.Fatalf("UpdateBit on an archived bit: %v", err)
		}
		if got := resp.Msg.GetBit().GetArchivedAt().AsTime(); !got.Equal(stamp) {
			t.Errorf("archived_at = %s, want it unchanged at %s", got, stamp)
		}
	})

	t.Run("CreateBitVersion still works", func(t *testing.T) {
		resp, err := h.Bits.CreateBitVersion(h.At(t, h.Now.Add(2*time.Hour)),
			connect.NewRequest(&setlistv1.CreateBitVersionRequest{
				BitId: bit.GetId(), Body: "a fix",
			}))
		if err != nil {
			t.Fatalf("CreateBitVersion on an archived bit: %v", err)
		}
		if got := resp.Msg.GetBit().GetArchivedAt().AsTime(); !got.Equal(stamp) {
			t.Errorf("archived_at = %s, want it unchanged at %s", got, stamp)
		}
	})
}

// TestArchiveBit_Idempotent pins spec §6.2: a retried archive keeps the
// ORIGINAL stamp. The clock is advanced an hour so a re-stamp would be
// unmistakable.
func TestArchiveBit_Idempotent(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "archive me twice"})

	first, err := h.Bits.ArchiveBit(h.Ctx(t), connect.NewRequest(&setlistv1.ArchiveBitRequest{
		BitId: bit.GetId(),
	}))
	if err != nil {
		t.Fatalf("first ArchiveBit: %v", err)
	}

	second, err := h.Bits.ArchiveBit(h.At(t, h.Now.Add(time.Hour)),
		connect.NewRequest(&setlistv1.ArchiveBitRequest{BitId: bit.GetId()}))
	if err != nil {
		t.Fatalf("second ArchiveBit: %v — it must be idempotent, not failed_precondition", err)
	}

	want := first.Msg.GetBit().GetArchivedAt().AsTime()
	if got := second.Msg.GetBit().GetArchivedAt().AsTime(); !got.Equal(want) {
		t.Errorf("archived_at after the retry = %s, want the original %s", got, want)
	}
}

func TestArchiveBit_NotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	_, err := h.Bits.ArchiveBit(h.Ctx(t), connect.NewRequest(&setlistv1.ArchiveBitRequest{
		BitId: "01950000-0000-7000-8000-0000000000bb",
	}))
	wantCode(t, err, connect.CodeNotFound, "bit_id")
}

func TestCreateBitVersion(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	tag := h.createTag(t, "tagged")
	bit := h.createBit(t, bitFixture{
		Title: "revised", Body: "first draft", TagIDs: []string{tag.GetId()},
	})

	resp, err := h.Bits.CreateBitVersion(h.Ctx(t), connect.NewRequest(&setlistv1.CreateBitVersionRequest{
		BitId: bit.GetId(), Body: "second draft", Note: ptr("  tightened the ending  "),
	}))
	if err != nil {
		t.Fatalf("CreateBitVersion: %v", err)
	}

	version := resp.Msg.GetBitVersion()
	if version.GetVersionNumber() != 2 {
		t.Errorf("version_number = %d, want 2", version.GetVersionNumber())
	}
	if version.GetNote() != "tightened the ending" {
		t.Errorf("note = %q, want it trimmed", version.GetNote())
	}

	// Spec §6.6: the response embeds the updated Bit so the detail screen
	// needs no follow-up GetBit after current_version_id moves.
	embedded := resp.Msg.GetBit()
	if embedded.GetCurrentVersionId() != version.GetId() {
		t.Errorf("embedded bit current_version_id = %q, want the new version %q",
			embedded.GetCurrentVersionId(), version.GetId())
	}
	assertTagNames(t, embedded.GetTags(), []string{"tagged"})

	t.Run("an empty note is unset, not an empty string", func(t *testing.T) {
		resp, err := h.Bits.CreateBitVersion(h.Ctx(t),
			connect.NewRequest(&setlistv1.CreateBitVersionRequest{
				BitId: bit.GetId(), Body: "third draft", Note: ptr("   "),
			}))
		if err != nil {
			t.Fatalf("CreateBitVersion: %v", err)
		}
		if resp.Msg.GetBitVersion().Note != nil {
			t.Errorf("note = %q, want unset", resp.Msg.GetBitVersion().GetNote())
		}
	})

	t.Run("unknown bit is not_found", func(t *testing.T) {
		_, err := h.Bits.CreateBitVersion(h.Ctx(t),
			connect.NewRequest(&setlistv1.CreateBitVersionRequest{
				BitId: "01950000-0000-7000-8000-0000000000cc", Body: "x",
			}))
		wantCode(t, err, connect.CodeNotFound, "bit_id")
	})
}

// TestCreateBitVersion_ConcurrentMonotonicity is the single most important
// test in the milestone: it is what proves the FOR UPDATE row lock in
// CreateBitVersion actually serializes the version-number allocation. Without
// it, concurrent edits read the same max and collide on
// bit_versions_bit_id_version_number_key.
func TestCreateBitVersion_ConcurrentMonotonicity(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "hot bit", Body: "v1"})

	const n = 8
	var wg sync.WaitGroup
	numbers := make([]int32, n)
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := h.Bits.CreateBitVersion(h.Ctx(t),
				connect.NewRequest(&setlistv1.CreateBitVersionRequest{
					BitId: bit.GetId(), Body: "concurrent body",
				}))
			if err != nil {
				errs[i] = err
				return
			}
			numbers[i] = resp.Msg.GetBitVersion().GetVersionNumber()
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent CreateBitVersion %d: %v", i, err)
		}
	}

	// Exactly 2..9, each once. Version 1 came from CreateBit.
	seen := make(map[int32]int, n)
	for _, number := range numbers {
		seen[number]++
	}
	for want := int32(2); want <= n+1; want++ {
		if seen[want] != 1 {
			t.Errorf("version %d allocated %d times, want exactly once (got %v)",
				want, seen[want], numbers)
		}
	}
}

func TestListBitVersions(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "many versions", Body: "v1"})
	for _, body := range []string{"v2", "v3", "v4", "v5"} {
		if _, err := h.Bits.CreateBitVersion(h.Ctx(t),
			connect.NewRequest(&setlistv1.CreateBitVersionRequest{
				BitId: bit.GetId(), Body: body,
			})); err != nil {
			t.Fatalf("CreateBitVersion(%s): %v", body, err)
		}
	}

	t.Run("newest first", func(t *testing.T) {
		resp, err := h.Bits.ListBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.ListBitVersionsRequest{BitId: bit.GetId()}))
		if err != nil {
			t.Fatalf("ListBitVersions: %v", err)
		}
		want := []int32{5, 4, 3, 2, 1}
		got := make([]int32, 0, len(resp.Msg.GetBitVersions()))
		for _, v := range resp.Msg.GetBitVersions() {
			got = append(got, v.GetVersionNumber())
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("version numbers mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("paginates newest first", func(t *testing.T) {
		var got []int32
		token := ""
		for pages := 0; ; pages++ {
			if pages > 5 {
				t.Fatal("pagination did not terminate")
			}
			resp, err := h.Bits.ListBitVersions(h.Ctx(t),
				connect.NewRequest(&setlistv1.ListBitVersionsRequest{
					BitId: bit.GetId(), PageSize: 2, PageToken: token,
				}))
			if err != nil {
				t.Fatalf("ListBitVersions: %v", err)
			}
			for _, v := range resp.Msg.GetBitVersions() {
				got = append(got, v.GetVersionNumber())
			}
			token = resp.Msg.GetNextPageToken()
			if token == "" {
				break
			}
		}
		if diff := cmp.Diff([]int32{5, 4, 3, 2, 1}, got); diff != "" {
			t.Errorf("paginated version numbers mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("unknown bit is not_found, not an empty page", func(t *testing.T) {
		_, err := h.Bits.ListBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.ListBitVersionsRequest{
				BitId: "01950000-0000-7000-8000-0000000000dd",
			}))
		wantCode(t, err, connect.CodeNotFound, "bit_id")
	})
}

func TestDiffBitVersions(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "diffable", Body: "alpha\nbravo\ncharlie"})
	v1 := bit.GetCurrentVersionId()

	revised, err := h.Bits.CreateBitVersion(h.Ctx(t),
		connect.NewRequest(&setlistv1.CreateBitVersionRequest{
			BitId: bit.GetId(), Body: "alpha\nBRAVO\ncharlie",
		}))
	if err != nil {
		t.Fatalf("CreateBitVersion: %v", err)
	}
	v2 := revised.Msg.GetBitVersion().GetId()

	t.Run("reports the changed line with context", func(t *testing.T) {
		resp, err := h.Bits.DiffBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.DiffBitVersionsRequest{
				BitId: bit.GetId(), FromVersionId: v1, ToVersionId: v2,
			}))
		if err != nil {
			t.Fatalf("DiffBitVersions: %v", err)
		}
		hunks := resp.Msg.GetHunks()
		if len(hunks) != 1 {
			t.Fatalf("hunks = %d, want 1", len(hunks))
		}
		if hunks[0].GetFromStartLine() != 1 || hunks[0].GetToStartLine() != 1 {
			t.Errorf("start lines = (%d, %d), want (1, 1)",
				hunks[0].GetFromStartLine(), hunks[0].GetToStartLine())
		}
		removed, added := diffTexts(hunks)
		if diff := cmp.Diff([]string{"bravo"}, removed); diff != "" {
			t.Errorf("removed mismatch (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"BRAVO"}, added); diff != "" {
			t.Errorf("added mismatch (-want +got):\n%s", diff)
		}
	})

	// The version picker issues exactly this pair on first paint, so it must
	// be legal and empty rather than an error.
	t.Run("a version against itself is legal and empty", func(t *testing.T) {
		resp, err := h.Bits.DiffBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.DiffBitVersionsRequest{
				BitId: bit.GetId(), FromVersionId: v1, ToVersionId: v1,
			}))
		if err != nil {
			t.Fatalf("DiffBitVersions(v1, v1): %v", err)
		}
		if got := len(resp.Msg.GetHunks()); got != 0 {
			t.Errorf("hunks = %d, want 0", got)
		}
	})

	// Spec decision 32: direction is unconstrained. Only the multisets are
	// asserted — LCS tie-breaking is not guaranteed to mirror, so demanding a
	// strict inverse would fail a correct differ.
	t.Run("reversed returns the mirrored content", func(t *testing.T) {
		forward, err := h.Bits.DiffBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.DiffBitVersionsRequest{
				BitId: bit.GetId(), FromVersionId: v1, ToVersionId: v2,
			}))
		if err != nil {
			t.Fatalf("DiffBitVersions forward: %v", err)
		}
		backward, err := h.Bits.DiffBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.DiffBitVersionsRequest{
				BitId: bit.GetId(), FromVersionId: v2, ToVersionId: v1,
			}))
		if err != nil {
			t.Fatalf("DiffBitVersions backward: %v", err)
		}

		fRemoved, fAdded := diffTexts(forward.Msg.GetHunks())
		bRemoved, bAdded := diffTexts(backward.Msg.GetHunks())
		if diff := cmp.Diff(sorted(fRemoved), sorted(bAdded)); diff != "" {
			t.Errorf("forward removals should be backward additions (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(sorted(fAdded), sorted(bRemoved)); diff != "" {
			t.Errorf("forward additions should be backward removals (-want +got):\n%s", diff)
		}
	})

	t.Run("unknown bit is not_found on bit_id", func(t *testing.T) {
		_, err := h.Bits.DiffBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.DiffBitVersionsRequest{
				BitId:         "01950000-0000-7000-8000-0000000000ee",
				FromVersionId: v1, ToVersionId: v2,
			}))
		wantCode(t, err, connect.CodeNotFound, "bit_id")
	})

	t.Run("a version that exists nowhere is not_found", func(t *testing.T) {
		_, err := h.Bits.DiffBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.DiffBitVersionsRequest{
				BitId:         bit.GetId(),
				FromVersionId: "01950000-0000-7000-8000-000000000e01",
				ToVersionId:   v2,
			}))
		wantCode(t, err, connect.CodeNotFound, "from_version_id")
	})

	// Exists, but belongs to another bit: invalid_argument, not not_found.
	t.Run("a version from another bit is invalid_argument", func(t *testing.T) {
		other := h.createBit(t, bitFixture{Title: "someone else", Body: "unrelated"})

		_, err := h.Bits.DiffBitVersions(h.Ctx(t),
			connect.NewRequest(&setlistv1.DiffBitVersionsRequest{
				BitId:         bit.GetId(),
				FromVersionId: other.GetCurrentVersionId(),
				ToVersionId:   v2,
			}))
		wantCode(t, err, connect.CodeInvalidArgument, "from_version_id")
	})
}

func TestBitService_ListBitPerformancesUnimplemented(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "no performances yet"})

	_, err := h.Bits.ListBitPerformances(h.Ctx(t),
		connect.NewRequest(&setlistv1.ListBitPerformancesRequest{BitId: bit.GetId()}))
	wantCode(t, err, connect.CodeUnimplemented, "")
}

func assertBitTitles(t *testing.T, bits []*setlistv1.Bit, want []string) {
	t.Helper()

	got := make([]string, 0, len(bits))
	for _, bit := range bits {
		got = append(got, bit.GetTitle())
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("bit titles mismatch (-want +got):\n%s", diff)
	}
}

func diffTexts(hunks []*setlistv1.DiffHunk) (removed, added []string) {
	removed, added = []string{}, []string{}
	for _, hunk := range hunks {
		for _, line := range hunk.GetLines() {
			switch line.GetType() {
			case setlistv1.DiffLineType_DIFF_LINE_TYPE_REMOVED:
				removed = append(removed, line.GetText())
			case setlistv1.DiffLineType_DIFF_LINE_TYPE_ADDED:
				added = append(added, line.GetText())
			}
		}
	}
	return removed, added
}

func sorted(in []string) []string {
	out := append([]string(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
