package server_test

import (
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// setlistFixture is the create-a-setlist helper's input. Zero values are
// filled in with something plausible so a test names only what it cares about.
type setlistFixture struct {
	Name      string
	TargetSec int32
	Template  bool
}

func (h *harness) createSetlist(t *testing.T, f setlistFixture) *setlistv1.Setlist {
	t.Helper()

	if f.Name == "" {
		f.Name = "a setlist"
	}

	resp, err := h.Setlists.CreateSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.CreateSetlistRequest{
		Name:              f.Name,
		TargetDurationSec: f.TargetSec,
		IsTemplate:        f.Template,
	}))
	if err != nil {
		t.Fatalf("CreateSetlist(%q): %v", f.Name, err)
	}
	return resp.Msg.GetSetlist()
}

// reorder sends the complete ordered list, which is the only way membership
// changes (spec §6.4). Notes are positional: nil leaves the slot noteless.
func (h *harness) reorder(
	t *testing.T,
	setlistID string,
	version int32,
	bitIDs []string,
	notes ...*string,
) (*setlistv1.Setlist, error) {
	t.Helper()

	items := make([]*setlistv1.ReorderSetlistItem, 0, len(bitIDs))
	for i, bitID := range bitIDs {
		var note *string
		if i < len(notes) {
			note = notes[i]
		}
		items = append(items, &setlistv1.ReorderSetlistItem{BitId: bitID, Note: note})
	}

	resp, err := h.Setlists.ReorderSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.ReorderSetlistRequest{
		SetlistId:       setlistID,
		Items:           items,
		ExpectedVersion: version,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetSetlist(), nil
}

func (h *harness) mustReorder(
	t *testing.T,
	setlistID string,
	version int32,
	bitIDs []string,
	notes ...*string,
) *setlistv1.Setlist {
	t.Helper()

	set, err := h.reorder(t, setlistID, version, bitIDs, notes...)
	if err != nil {
		t.Fatalf("ReorderSetlist: %v", err)
	}
	return set
}

// itemBitIDs is what almost every ordering assertion compares.
func itemBitIDs(set *setlistv1.Setlist) []string {
	out := make([]string, 0, len(set.GetItems()))
	for _, item := range set.GetItems() {
		out = append(out, item.GetBitId())
	}
	return out
}

// assertPositions pins the invariant every other test leans on: positions are
// 1..n and contiguous, because ReorderSetlist is the only thing that assigns
// them and it uses the list index.
func assertPositions(t *testing.T, set *setlistv1.Setlist) {
	t.Helper()
	for i, item := range set.GetItems() {
		if want := int32(i + 1); item.GetPosition() != want {
			t.Errorf("items[%d].position = %d, want %d", i, item.GetPosition(), want)
		}
	}
}

func TestCreateSetlist(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	set := h.createSetlist(t, setlistFixture{Name: "  the hour  ", TargetSec: 3600})

	if set.GetName() != "the hour" {
		t.Errorf("name = %q, want it trimmed to %q", set.GetName(), "the hour")
	}
	// Spec §6.4: version starts at 1 and is what the first reorder's
	// expected_version has to match.
	if set.GetVersion() != 1 {
		t.Errorf("version = %d, want 1", set.GetVersion())
	}
	if set.GetTargetDurationSec() != 3600 {
		t.Errorf("target_duration_sec = %d, want 3600", set.GetTargetDurationSec())
	}
	if set.GetIsTemplate() {
		t.Error("is_template = true, want false")
	}
	if len(set.GetItems()) != 0 {
		t.Errorf("items = %d, want an empty setlist", len(set.GetItems()))
	}
	if set.GetEstimatedDurationSec() != 0 {
		t.Errorf("estimated_duration_sec = %d, want 0", set.GetEstimatedDurationSec())
	}
	if got := set.GetCreatedAt().AsTime(); !got.Equal(h.Now) {
		t.Errorf("created_at = %s, want %s", got, h.Now)
	}
}

func TestCreateSetlist_BlankName(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	// protovalidate's min_len 1 passes "   ", so the handler is what rejects
	// it — and it must, or the response would violate the same rule.
	_, err := h.Setlists.CreateSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.CreateSetlistRequest{
		Name: "   ",
	}))
	wantCode(t, err, connect.CodeInvalidArgument, "name")
}

func TestGetSetlist_NotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	_, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: "01950000-0000-7000-8000-0000000000ff",
	}))
	wantCode(t, err, connect.CodeNotFound, "setlist_id")
}

// TestReorderSetlist_ReplacesCollection is the core of spec §6.4: adding,
// removing and reordering are all the same call.
func TestReorderSetlist_ReplacesCollection(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	opener := h.createBit(t, bitFixture{Title: "opener", DurationSec: 300})
	middle := h.createBit(t, bitFixture{Title: "middle", DurationSec: 240})
	closer := h.createBit(t, bitFixture{Title: "closer", DurationSec: 420})

	set := h.createSetlist(t, setlistFixture{Name: "the hour", TargetSec: 900})

	// Add three.
	set = h.mustReorder(t, set.GetId(), set.GetVersion(),
		[]string{opener.GetId(), middle.GetId(), closer.GetId()})

	if diff := cmp.Diff(
		[]string{opener.GetId(), middle.GetId(), closer.GetId()},
		itemBitIDs(set),
	); diff != "" {
		t.Errorf("items after add (-want +got):\n%s", diff)
	}
	assertPositions(t, set)
	if set.GetVersion() != 2 {
		t.Errorf("version = %d, want 2 after one reorder", set.GetVersion())
	}
	// Spec §4.3: the sum is server-computed and returned on the wire.
	if want := int32(300 + 240 + 420); set.GetEstimatedDurationSec() != want {
		t.Errorf("estimated_duration_sec = %d, want %d", set.GetEstimatedDurationSec(), want)
	}

	// Reorder and drop one, in a single call.
	set = h.mustReorder(t, set.GetId(), set.GetVersion(),
		[]string{closer.GetId(), opener.GetId()})

	if diff := cmp.Diff([]string{closer.GetId(), opener.GetId()}, itemBitIDs(set)); diff != "" {
		t.Errorf("items after reorder+remove (-want +got):\n%s", diff)
	}
	assertPositions(t, set)
	if want := int32(420 + 300); set.GetEstimatedDurationSec() != want {
		t.Errorf("estimated_duration_sec = %d, want %d", set.GetEstimatedDurationSec(), want)
	}

	// Empty is a legitimate collection, not a no-op.
	set = h.mustReorder(t, set.GetId(), set.GetVersion(), nil)
	if len(set.GetItems()) != 0 {
		t.Errorf("items = %d, want the setlist emptied", len(set.GetItems()))
	}
	if set.GetEstimatedDurationSec() != 0 {
		t.Errorf("estimated_duration_sec = %d, want 0", set.GetEstimatedDurationSec())
	}

	// GetSetlist agrees with what the reorder returned.
	resp, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: set.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetSetlist: %v", err)
	}
	if got := resp.Msg.GetSetlist().GetVersion(); got != set.GetVersion() {
		t.Errorf("GetSetlist version = %d, want %d", got, set.GetVersion())
	}
}

// TestReorderSetlist_StaleVersion is the optimistic-concurrency contract: a
// client that reordered from a stale read is refused rather than clobbering.
func TestReorderSetlist_StaleVersion(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "opener"})
	set := h.createSetlist(t, setlistFixture{Name: "the hour"})

	stale := set.GetVersion()
	set = h.mustReorder(t, set.GetId(), stale, []string{bit.GetId()})

	_, err := h.reorder(t, set.GetId(), stale, nil)
	wantCode(t, err, connect.CodeFailedPrecondition, "expected_version")

	// The refused call changed nothing.
	resp, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: set.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetSetlist: %v", err)
	}
	if got := len(resp.Msg.GetSetlist().GetItems()); got != 1 {
		t.Errorf("items = %d, want the rejected reorder to have changed nothing", got)
	}
}

// TestUpdateSetlist_BumpsVersionAndInvalidatesReorder pins the decision that
// name and items are ONE optimistic-concurrency unit.
func TestUpdateSetlist_BumpsVersionAndInvalidatesReorder(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "opener", DurationSec: 120})
	set := h.createSetlist(t, setlistFixture{Name: "the hour", TargetSec: 3600})
	set = h.mustReorder(t, set.GetId(), set.GetVersion(), []string{bit.GetId()})

	held := set.GetVersion()

	resp, err := h.Setlists.UpdateSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateSetlistRequest{
		SetlistId:         set.GetId(),
		Name:              ptr("  the tight hour  "),
		TargetDurationSec: ptr(int32(2700)),
		IsTemplate:        ptr(true),
	}))
	if err != nil {
		t.Fatalf("UpdateSetlist: %v", err)
	}
	updated := resp.Msg.GetSetlist()

	if updated.GetName() != "the tight hour" {
		t.Errorf("name = %q, want it trimmed", updated.GetName())
	}
	if updated.GetTargetDurationSec() != 2700 {
		t.Errorf("target_duration_sec = %d, want 2700", updated.GetTargetDurationSec())
	}
	if !updated.GetIsTemplate() {
		t.Error("is_template = false, want true")
	}
	if updated.GetVersion() != held+1 {
		t.Errorf("version = %d, want %d", updated.GetVersion(), held+1)
	}
	// UpdateSetlist never touches items (spec §6.2) but must still return them.
	if got := len(updated.GetItems()); got != 1 {
		t.Errorf("items = %d, want the collection untouched at 1", got)
	}
	if updated.GetEstimatedDurationSec() != 120 {
		t.Errorf("estimated_duration_sec = %d, want 120", updated.GetEstimatedDurationSec())
	}

	// The rename invalidated the version the client was holding.
	_, err = h.reorder(t, set.GetId(), held, nil)
	wantCode(t, err, connect.CodeFailedPrecondition, "expected_version")
}

func TestUpdateSetlist_PartialLeavesTheRestAlone(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	set := h.createSetlist(t, setlistFixture{Name: "the hour", TargetSec: 3600, Template: true})

	resp, err := h.Setlists.UpdateSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateSetlistRequest{
		SetlistId: set.GetId(),
		Name:      ptr("renamed"),
	}))
	if err != nil {
		t.Fatalf("UpdateSetlist: %v", err)
	}
	updated := resp.Msg.GetSetlist()

	if updated.GetTargetDurationSec() != 3600 {
		t.Errorf("target_duration_sec = %d, want it left at 3600", updated.GetTargetDurationSec())
	}
	if !updated.GetIsTemplate() {
		t.Error("is_template = false, want it left true")
	}

	// 0 is a real value for the target — "no target" — not an absence.
	resp, err = h.Setlists.UpdateSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateSetlistRequest{
		SetlistId:         set.GetId(),
		TargetDurationSec: ptr(int32(0)),
	}))
	if err != nil {
		t.Fatalf("UpdateSetlist clearing target: %v", err)
	}
	if got := resp.Msg.GetSetlist().GetTargetDurationSec(); got != 0 {
		t.Errorf("target_duration_sec = %d, want 0 to clear the target", got)
	}
}

// TestReorderSetlist_Notes covers the per-slot note, including that a full
// replace which omits it drops it.
func TestReorderSetlist_Notes(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	first := h.createBit(t, bitFixture{Title: "first"})
	second := h.createBit(t, bitFixture{Title: "second"})
	set := h.createSetlist(t, setlistFixture{Name: "the hour"})

	set = h.mustReorder(t, set.GetId(), set.GetVersion(),
		[]string{first.GetId(), second.GetId()},
		ptr("  slow down  "), ptr("   "))

	if got := set.GetItems()[0].GetNote(); got != "slow down" {
		t.Errorf("items[0].note = %q, want it trimmed to %q", got, "slow down")
	}
	// Spec §6.6: text that trims to empty IS the absence of text.
	if set.GetItems()[1].Note != nil {
		t.Errorf("items[1].note = %v, want unset for a whitespace-only note", set.GetItems()[1].Note)
	}

	// The list is a full replace, so a resend without the note drops it.
	set = h.mustReorder(t, set.GetId(), set.GetVersion(),
		[]string{first.GetId(), second.GetId()})
	if set.GetItems()[0].Note != nil {
		t.Errorf("items[0].note = %v, want the replace to have dropped it", set.GetItems()[0].Note)
	}
}

func TestReorderSetlist_UnknownBitNamesTheIndex(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	known := h.createBit(t, bitFixture{Title: "opener"})
	set := h.createSetlist(t, setlistFixture{Name: "the hour"})
	set = h.mustReorder(t, set.GetId(), set.GetVersion(), []string{known.GetId()})

	// Spec §6.2: an unknown element of an input list is invalid_argument with
	// the offending INDEX named, not not_found.
	_, err := h.reorder(t, set.GetId(), set.GetVersion(), []string{
		known.GetId(),
		"01950000-0000-7000-8000-0000000000ff",
	})
	wantCode(t, err, connect.CodeInvalidArgument, "items[1].bit_id")

	// It failed before the delete half of the replace, so nothing rolled back
	// to an empty setlist.
	resp, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: set.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetSetlist: %v", err)
	}
	if got := len(resp.Msg.GetSetlist().GetItems()); got != 1 {
		t.Errorf("items = %d, want the rejected reorder to have changed nothing", got)
	}
}

func TestReorderSetlist_DuplicateBitRejected(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "opener"})
	set := h.createSetlist(t, setlistFixture{Name: "the hour"})

	// Spec §4.1: a callback is a delivery technique, not a second row. This
	// one is caught by the proto's CEL rule, so it carries
	// buf.validate.Violations rather than our ErrorDetail — hence no field.
	_, err := h.reorder(t, set.GetId(), set.GetVersion(), []string{bit.GetId(), bit.GetId()})
	wantCode(t, err, connect.CodeInvalidArgument, "")
}

func TestReorderSetlist_NotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	_, err := h.reorder(t, "01950000-0000-7000-8000-0000000000ff", 1, nil)
	wantCode(t, err, connect.CodeNotFound, "setlist_id")
}

// TestReorderSetlist_KeepsArchivedBits is load-bearing: the builder resends
// the whole collection on every drag, so rejecting or dropping archived bits
// would silently delete them from the set (spec §4.1).
func TestReorderSetlist_KeepsArchivedBits(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	live := h.createBit(t, bitFixture{Title: "live", DurationSec: 120})
	doomed := h.createBit(t, bitFixture{Title: "doomed", DurationSec: 180})
	set := h.createSetlist(t, setlistFixture{Name: "the hour"})
	set = h.mustReorder(t, set.GetId(), set.GetVersion(),
		[]string{live.GetId(), doomed.GetId()})

	if _, err := h.Bits.ArchiveBit(h.Ctx(t), connect.NewRequest(&setlistv1.ArchiveBitRequest{
		BitId: doomed.GetId(),
	})); err != nil {
		t.Fatalf("ArchiveBit: %v", err)
	}

	resp, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: set.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetSetlist: %v", err)
	}
	loaded := resp.Msg.GetSetlist()

	if got := len(loaded.GetItems()); got != 2 {
		t.Fatalf("items = %d, want the archived bit to have stayed", got)
	}
	// It still counts toward the duration, and the builder can flag it.
	if want := int32(120 + 180); loaded.GetEstimatedDurationSec() != want {
		t.Errorf("estimated_duration_sec = %d, want %d — an archived bit still counts",
			loaded.GetEstimatedDurationSec(), want)
	}
	if loaded.GetItems()[1].GetBit().GetArchivedAt() == nil {
		t.Error("items[1].bit.archived_at is unset, want the builder to be able to flag it")
	}

	// And the next drag, which resends the whole collection, is accepted.
	reordered := h.mustReorder(t, set.GetId(), loaded.GetVersion(),
		[]string{doomed.GetId(), live.GetId()})
	if got := len(reordered.GetItems()); got != 2 {
		t.Errorf("items = %d, want a reorder carrying an archived bit to succeed", got)
	}
}

func TestDeleteSetlist(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	bit := h.createBit(t, bitFixture{Title: "opener"})
	set := h.createSetlist(t, setlistFixture{Name: "the hour"})
	set = h.mustReorder(t, set.GetId(), set.GetVersion(), []string{bit.GetId()})

	if _, err := h.Setlists.DeleteSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.DeleteSetlistRequest{
		SetlistId: set.GetId(),
	})); err != nil {
		t.Fatalf("DeleteSetlist: %v", err)
	}

	_, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: set.GetId(),
	}))
	wantCode(t, err, connect.CodeNotFound, "setlist_id")

	// The bit is untouched — deleting a plan does not delete the material.
	if _, err := h.Bits.GetBit(h.Ctx(t), connect.NewRequest(&setlistv1.GetBitRequest{
		BitId: bit.GetId(),
	})); err != nil {
		t.Errorf("GetBit after deleting its setlist: %v", err)
	}

	// A second delete is not_found, not a silent success.
	_, err = h.Setlists.DeleteSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.DeleteSetlistRequest{
		SetlistId: set.GetId(),
	}))
	wantCode(t, err, connect.CodeNotFound, "setlist_id")
}

func TestDuplicateSetlist(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	first := h.createBit(t, bitFixture{Title: "first", DurationSec: 120})
	second := h.createBit(t, bitFixture{Title: "second", DurationSec: 240})

	source := h.createSetlist(t, setlistFixture{Name: "the hour", TargetSec: 3600, Template: true})
	source = h.mustReorder(t, source.GetId(), source.GetVersion(),
		[]string{first.GetId(), second.GetId()}, ptr("slow down"))

	resp, err := h.Setlists.DuplicateSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.DuplicateSetlistRequest{
		SetlistId: source.GetId(),
	}))
	if err != nil {
		t.Fatalf("DuplicateSetlist: %v", err)
	}
	copied := resp.Msg.GetSetlist()

	if copied.GetId() == source.GetId() {
		t.Fatal("the copy has the source's id")
	}
	if copied.GetName() != "the hour (copy)" {
		t.Errorf("name = %q, want a derived copy name", copied.GetName())
	}
	// A fresh setlist, so a fresh version — the copy has no history.
	if copied.GetVersion() != 1 {
		t.Errorf("version = %d, want 1", copied.GetVersion())
	}
	if copied.GetTargetDurationSec() != 3600 || !copied.GetIsTemplate() {
		t.Errorf("target/template = %d/%v, want them carried over",
			copied.GetTargetDurationSec(), copied.GetIsTemplate())
	}
	if diff := cmp.Diff([]string{first.GetId(), second.GetId()}, itemBitIDs(copied)); diff != "" {
		t.Errorf("copied items (-want +got):\n%s", diff)
	}
	assertPositions(t, copied)
	if got := copied.GetItems()[0].GetNote(); got != "slow down" {
		t.Errorf("items[0].note = %q, want the note copied", got)
	}
	if want := int32(360); copied.GetEstimatedDurationSec() != want {
		t.Errorf("estimated_duration_sec = %d, want %d", copied.GetEstimatedDurationSec(), want)
	}

	// Item ids are the copy's own: editing one setlist must not touch the
	// other.
	if copied.GetItems()[0].GetId() == source.GetItems()[0].GetId() {
		t.Error("the copy reused the source's item id")
	}
	if copied.GetItems()[0].GetSetlistId() != copied.GetId() {
		t.Error("a copied item still points at the source setlist")
	}

	// Reordering the copy leaves the source alone.
	h.mustReorder(t, copied.GetId(), copied.GetVersion(), []string{second.GetId()})
	after, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: source.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetSetlist: %v", err)
	}
	if got := len(after.Msg.GetSetlist().GetItems()); got != 2 {
		t.Errorf("source items = %d, want 2 — the copy is independent", got)
	}
}

func TestDuplicateSetlist_ExplicitName(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	source := h.createSetlist(t, setlistFixture{Name: "the hour"})

	resp, err := h.Setlists.DuplicateSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.DuplicateSetlistRequest{
		SetlistId: source.GetId(),
		Name:      ptr("  the half  "),
	}))
	if err != nil {
		t.Fatalf("DuplicateSetlist: %v", err)
	}
	if got := resp.Msg.GetSetlist().GetName(); got != "the half" {
		t.Errorf("name = %q, want it trimmed to %q", got, "the half")
	}
}

// TestDuplicateSetlist_LongNameStaysInRange pins the code-point truncation:
// the derived name must not push the copy past the proto's max_len, and it
// must not split a rune while getting there.
func TestDuplicateSetlist_LongNameStaysInRange(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	long := ""
	for range 200 {
		long += "ş"
	}
	source := h.createSetlist(t, setlistFixture{Name: long})

	resp, err := h.Setlists.DuplicateSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.DuplicateSetlistRequest{
		SetlistId: source.GetId(),
	}))
	if err != nil {
		t.Fatalf("DuplicateSetlist: %v", err)
	}
	// The response validator in the harness already enforces max_len; this
	// asserts the shape rather than merely surviving.
	name := resp.Msg.GetSetlist().GetName()
	if got := len([]rune(name)); got != 200 {
		t.Errorf("copy name is %d code points, want exactly the 200 cap", got)
	}
	if want := "ş (copy)"; name[len(name)-len(want):] != want {
		t.Errorf("copy name ends %q, want it to end %q", name[len(name)-len(want):], want)
	}
}

func TestListSetlists_PagesAndFilters(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	plain := h.createSetlist(t, setlistFixture{Name: "plain"})
	template := h.createSetlist(t, setlistFixture{Name: "template", Template: true})

	// Newest-inserted first, like ListBits.
	resp, err := h.Setlists.ListSetlists(h.Ctx(t), connect.NewRequest(&setlistv1.ListSetlistsRequest{}))
	if err != nil {
		t.Fatalf("ListSetlists: %v", err)
	}
	if diff := cmp.Diff(
		[]string{template.GetId(), plain.GetId()},
		setlistIDs(resp.Msg.GetSetlists()),
	); diff != "" {
		t.Errorf("setlists (-want +got):\n%s", diff)
	}
	if resp.Msg.GetNextPageToken() != "" {
		t.Errorf("next_page_token = %q, want empty on the last page", resp.Msg.GetNextPageToken())
	}

	// is_template is a three-state filter: unset means both.
	resp, err = h.Setlists.ListSetlists(h.Ctx(t), connect.NewRequest(&setlistv1.ListSetlistsRequest{
		IsTemplate: ptr(true),
	}))
	if err != nil {
		t.Fatalf("ListSetlists(templates): %v", err)
	}
	if diff := cmp.Diff([]string{template.GetId()}, setlistIDs(resp.Msg.GetSetlists())); diff != "" {
		t.Errorf("templates (-want +got):\n%s", diff)
	}

	resp, err = h.Setlists.ListSetlists(h.Ctx(t), connect.NewRequest(&setlistv1.ListSetlistsRequest{
		IsTemplate: ptr(false),
	}))
	if err != nil {
		t.Fatalf("ListSetlists(non-templates): %v", err)
	}
	if diff := cmp.Diff([]string{plain.GetId()}, setlistIDs(resp.Msg.GetSetlists())); diff != "" {
		t.Errorf("non-templates (-want +got):\n%s", diff)
	}

	// One per page, walked to the end.
	var walked []string
	token := ""
	for range 3 {
		page, err := h.Setlists.ListSetlists(h.Ctx(t), connect.NewRequest(&setlistv1.ListSetlistsRequest{
			PageSize: 1, PageToken: token,
		}))
		if err != nil {
			t.Fatalf("ListSetlists(page): %v", err)
		}
		walked = append(walked, setlistIDs(page.Msg.GetSetlists())...)
		token = page.Msg.GetNextPageToken()
		if token == "" {
			break
		}
	}
	if diff := cmp.Diff([]string{template.GetId(), plain.GetId()}, walked); diff != "" {
		t.Errorf("paged walk (-want +got):\n%s", diff)
	}
	if token != "" {
		t.Errorf("next_page_token = %q after the last page, want empty", token)
	}
}

// TestListSetlists_RejectsForeignPageToken pins the token kind: a bits cursor
// replayed here must fail rather than return a plausible, wrong page.
func TestListSetlists_RejectsForeignPageToken(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	for range 2 {
		h.createBit(t, bitFixture{Title: "a bit"})
	}

	bits, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{PageSize: 1}))
	if err != nil {
		t.Fatalf("ListBits: %v", err)
	}
	if bits.Msg.GetNextPageToken() == "" {
		t.Fatal("ListBits returned no page token to replay")
	}

	_, err = h.Setlists.ListSetlists(h.Ctx(t), connect.NewRequest(&setlistv1.ListSetlistsRequest{
		PageToken: bits.Msg.GetNextPageToken(),
	}))
	wantCode(t, err, connect.CodeInvalidArgument, "page_token")
}

// TestListSetlists_CarriesItemsAndTags pins the decision to populate items on
// list rows: the list screen needs the count and the duration, and Setlist
// carries no count field to answer that more cheaply.
func TestListSetlists_CarriesItemsAndTags(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	tag := h.createTag(t, "closer")
	bit := h.createBit(t, bitFixture{
		Title: "opener", DurationSec: 300, TagIDs: []string{tag.GetId()},
	})

	set := h.createSetlist(t, setlistFixture{Name: "the hour"})
	h.mustReorder(t, set.GetId(), set.GetVersion(), []string{bit.GetId()})

	resp, err := h.Setlists.ListSetlists(h.Ctx(t), connect.NewRequest(&setlistv1.ListSetlistsRequest{}))
	if err != nil {
		t.Fatalf("ListSetlists: %v", err)
	}
	if len(resp.Msg.GetSetlists()) != 1 {
		t.Fatalf("setlists = %d, want 1", len(resp.Msg.GetSetlists()))
	}
	listed := resp.Msg.GetSetlists()[0]

	if got := len(listed.GetItems()); got != 1 {
		t.Fatalf("items = %d, want the list row to carry them", got)
	}
	if listed.GetEstimatedDurationSec() != 300 {
		t.Errorf("estimated_duration_sec = %d, want 300", listed.GetEstimatedDurationSec())
	}
	// Bit.tags is server-populated wherever a Bit appears (spec §6.6), and a
	// setlist item's bit is no exception.
	assertTagNames(t, listed.GetItems()[0].GetBit().GetTags(), []string{"closer"})
}

// TestReorderSetlist_ConcurrentDragsSerialize is the reason GetSetlistForUpdate
// exists: without the row lock two drags could both pass the version check and
// interleave their delete/insert pairs.
func TestReorderSetlist_ConcurrentDragsSerialize(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	first := h.createBit(t, bitFixture{Title: "first"})
	second := h.createBit(t, bitFixture{Title: "second"})
	set := h.createSetlist(t, setlistFixture{Name: "the hour"})

	const racers = 8
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		succeeded int
	)
	for i := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Every racer sends the SAME expected_version, so exactly one can
			// win by definition.
			order := []string{first.GetId(), second.GetId()}
			if i%2 == 1 {
				order = []string{second.GetId(), first.GetId()}
			}
			if _, err := h.reorder(t, set.GetId(), set.GetVersion(), order); err == nil {
				mu.Lock()
				succeeded++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if succeeded != 1 {
		t.Errorf("%d of %d concurrent reorders succeeded, want exactly 1", succeeded, racers)
	}

	resp, err := h.Setlists.GetSetlist(h.Ctx(t), connect.NewRequest(&setlistv1.GetSetlistRequest{
		SetlistId: set.GetId(),
	}))
	if err != nil {
		t.Fatalf("GetSetlist: %v", err)
	}
	final := resp.Msg.GetSetlist()
	if got := len(final.GetItems()); got != 2 {
		t.Errorf("items = %d, want the winner's 2 with no interleaving", got)
	}
	assertPositions(t, final)
	if final.GetVersion() != 2 {
		t.Errorf("version = %d, want exactly one bump", final.GetVersion())
	}
}

func setlistIDs(sets []*setlistv1.Setlist) []string {
	out := make([]string, 0, len(sets))
	for _, set := range sets {
		out = append(out, set.GetId())
	}
	return out
}
