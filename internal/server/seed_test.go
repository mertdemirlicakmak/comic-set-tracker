package server_test

import (
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	testv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1"
	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// The handles the "basic" fixture promises. The test repo will hard-code
// these strings; this list is what keeps a renamed handle from being
// discovered by a red suite in another repository.
var basicHandles = []string{
	"tag_crowdwork",
	"venue_basement",
	"bit_opener", "bit_opener_v1",
	"bit_closer", "bit_closer_v1", "bit_closer_v2",
	"bit_draft", "bit_draft_v1",
	"setlist_friday", "setlist_item_opener", "setlist_item_closer",
	"show_next",
}

func TestSeedBasic(t *testing.T) {
	h := newHarness(t)
	ctx := h.Ctx(t)

	resp, err := h.Test.Seed(ctx, connect.NewRequest(&testv1.SeedRequest{Fixture: "basic"}))
	if err != nil {
		// The interceptor sanitizes internals; the log line carries the cause.
		t.Fatalf("Seed(basic): %v\nserver logs:\n%s", err, h.Logs.String())
	}
	ids := resp.Msg.GetCreatedIds()
	for _, handle := range basicHandles {
		raw, ok := ids[handle]
		if !ok {
			t.Errorf("Seed(basic) returned no id for handle %q", handle)
			continue
		}
		if _, err := uuid.Parse(raw); err != nil {
			t.Errorf("Seed(basic) handle %q = %q, not a UUID: %v", handle, raw, err)
		}
	}
	if len(ids) != len(basicHandles) {
		t.Errorf("Seed(basic) returned %d ids, want %d: %v", len(ids), len(basicHandles), ids)
	}

	// The graph must be readable through the PRODUCT API — a fixture only the
	// database can see is a fixture written in the wrong vocabulary.
	bit, err := h.Bits.GetBit(ctx, connect.NewRequest(&setlistv1.GetBitRequest{
		BitId: ids["bit_closer"],
	}))
	if err != nil {
		t.Fatalf("GetBit(bit_closer): %v", err)
	}
	if got := bit.Msg.GetBit().GetStatus(); got != setlistv1.BitStatus_BIT_STATUS_ACTIVE {
		t.Errorf("bit_closer status = %v, want ACTIVE", got)
	}
	if got := bit.Msg.GetCurrentVersion().GetVersionNumber(); got != 2 {
		t.Errorf("bit_closer current version = %d, want 2", got)
	}
	if got := bit.Msg.GetCurrentVersion().GetId(); got != ids["bit_closer_v2"] {
		t.Errorf("bit_closer current version id = %s, want handle bit_closer_v2 = %s", got, ids["bit_closer_v2"])
	}
	tags := bit.Msg.GetBit().GetTags()
	if len(tags) != 1 || tags[0].GetName() != "crowdwork" {
		t.Errorf("bit_closer tags = %v, want exactly [crowdwork]", tags)
	}

	setlist, err := h.Setlists.GetSetlist(ctx, connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: ids["setlist_friday"],
	}))
	if err != nil {
		t.Fatalf("GetSetlist(setlist_friday): %v", err)
	}
	items := setlist.Msg.GetSetlist().GetItems()
	if len(items) != 2 {
		t.Fatalf("setlist_friday has %d items, want 2", len(items))
	}
	if items[0].GetBitId() != ids["bit_opener"] || items[1].GetBitId() != ids["bit_closer"] {
		t.Errorf("setlist_friday order = [%s %s], want [bit_opener bit_closer]",
			items[0].GetBitId(), items[1].GetBitId())
	}

	show, err := h.Shows.GetShow(ctx, connect.NewRequest(&setlistv1.GetShowRequest{
		ShowId: ids["show_next"],
	}))
	if err != nil {
		t.Fatalf("GetShow(show_next): %v", err)
	}
	if show.Msg.GetShow().GetLogged() {
		t.Error("show_next is logged; the fixture must leave logging to the product API")
	}
	if got := show.Msg.GetShow().GetSetlistId(); got != ids["setlist_friday"] {
		t.Errorf("show_next setlist = %s, want handle setlist_friday = %s", got, ids["setlist_friday"])
	}
}

func TestSeedUnknownFixture(t *testing.T) {
	h := newHarness(t)

	_, err := h.Test.Seed(h.Ctx(t), connect.NewRequest(&testv1.SeedRequest{Fixture: "no-such"}))
	if got := connect.CodeOf(err); got != connect.CodeInvalidArgument {
		t.Fatalf("Seed(no-such) code = %v (err %v), want invalid_argument", got, err)
	}
	// The error must NAME the known fixtures — the test repo's first
	// debugging step is reading this message.
	var cerr *connect.Error
	if errors.As(err, &cerr) && !strings.Contains(cerr.Message(), "basic") {
		t.Errorf("Seed(no-such) message %q does not name the known fixtures", cerr.Message())
	}
}

// Seeding a dirty database is refused with guidance, and Reset + Seed is the
// documented recovery — the cycle the test repo will run before every case.
func TestSeedTwiceThenReset(t *testing.T) {
	h := newHarness(t)
	ctx := h.Ctx(t)
	seed := func() (*connect.Response[testv1.SeedResponse], error) {
		return h.Test.Seed(ctx, connect.NewRequest(&testv1.SeedRequest{Fixture: "basic"}))
	}

	if _, err := seed(); err != nil {
		t.Fatalf("first Seed: %v", err)
	}
	if _, err := seed(); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("second Seed code = %v (err %v), want failed_precondition", connect.CodeOf(err), err)
	}
	if _, err := h.Test.Reset(ctx, connect.NewRequest(&testv1.ResetRequest{})); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if _, err := seed(); err != nil {
		t.Fatalf("Seed after Reset: %v", err)
	}
}
