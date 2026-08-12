package rpc

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/clock"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// SetlistService implements setlist.v1.SetlistService.
//
// Like BitService it does NOT embed UnimplementedSetlistServiceHandler:
// embedding means a typo compiles and silently serves Unimplemented forever.
type SetlistService struct {
	store *store.Store
}

// NewSetlistService builds the service over an open store.
func NewSetlistService(st *store.Store) *SetlistService { return &SetlistService{store: st} }

var _ setlistv1connect.SetlistServiceHandler = (*SetlistService)(nil)

// The proto's cap on a setlist's item collection. Repeated here because the
// handler enforces it on a path protovalidate does not cover: a duplicate of
// a setlist that was filled before the cap existed.
const maxSetlistItems = 200

// CreateSetlist creates an empty setlist. Bits arrive via ReorderSetlist —
// adding and removing are the same operation as reordering (spec §6.4).
func (s *SetlistService) CreateSetlist(
	ctx context.Context,
	req *connect.Request[setlistv1.CreateSetlistRequest],
) (*connect.Response[setlistv1.CreateSetlistResponse], error) {
	msg := req.Msg

	// protovalidate's min_len 1 passes "   ", and an all-whitespace name
	// would come back out violating the same rule on the response.
	name := strings.TrimSpace(msg.GetName())
	if name == "" {
		return nil, invalidArgument("name", "name must not be blank")
	}

	id, err := newID()
	if err != nil {
		return nil, internalError("creating setlist", err)
	}

	row, err := s.store.Q().CreateSetlist(ctx, store.CreateSetlistParams{
		ID:                id,
		Name:              name,
		TargetDurationSec: msg.GetTargetDurationSec(),
		IsTemplate:        msg.GetIsTemplate(),
		CreatedAt:         clock.FromContext(ctx).Now().UTC(),
	})
	if err != nil {
		return nil, toConnectError(err, "creating setlist")
	}

	return connect.NewResponse(&setlistv1.CreateSetlistResponse{
		Setlist: setlistToProto(row, nil),
	}), nil
}

// GetSetlist returns a setlist with its items and each item's bit, so the
// builder needs no extra fetches (spec §6.6).
func (s *SetlistService) GetSetlist(
	ctx context.Context,
	req *connect.Request[setlistv1.GetSetlistRequest],
) (*connect.Response[setlistv1.GetSetlistResponse], error) {
	setlistID, err := parseUUID("setlist_id", req.Msg.GetSetlistId())
	if err != nil {
		return nil, err
	}

	q := s.store.Q()

	// The setlist row is read BEFORE its items, and the order matters. Under
	// READ COMMITTED these two statements can straddle a concurrent
	// ReorderSetlist; this way the client can only end up with an old version
	// beside new items, so its next reorder is rejected as stale. Reading
	// items first would hand it a NEW version beside old items, and that
	// reorder would be accepted and would silently clobber the other writer.
	row, err := q.GetSetlist(ctx, setlistID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFound("setlist_id", "setlist not found")
		}
		return nil, toConnectError(err, "loading setlist")
	}

	items, err := loadSetlistItems(ctx, q, []uuid.UUID{setlistID})
	if err != nil {
		return nil, toConnectError(err, "loading setlist")
	}

	return connect.NewResponse(&setlistv1.GetSetlistResponse{
		Setlist: setlistToProto(row, items[setlistID]),
	}), nil
}

// ListSetlists lists setlists newest-inserted first, optionally filtered to
// templates or to non-templates.
//
// Items ARE populated on list rows. setlist.proto permits omitting them, but
// the list screen needs both the bit count and the duration to be useful, and
// Setlist carries no count field to answer that more cheaply. One batch query
// serves the whole page, so the cost is a round trip's worth of rows, not an
// N+1.
func (s *SetlistService) ListSetlists(
	ctx context.Context,
	req *connect.Request[setlistv1.ListSetlistsRequest],
) (*connect.Response[setlistv1.ListSetlistsResponse], error) {
	msg := req.Msg

	after, err := decodeSetlistsCursor(msg.GetPageToken())
	if err != nil {
		return nil, err
	}

	limit := pageLimit(msg.GetPageSize())
	q := s.store.Q()
	rows, err := q.ListSetlists(ctx, store.ListSetlistsParams{
		AfterID: after,
		// Absent means "both kinds", which is a nil *bool, not false.
		IsTemplate: msg.IsTemplate,
		// One more than asked for; trimmed back off below.
		PageLimit: limit + 1,
	})
	if err != nil {
		return nil, toConnectError(err, "listing setlists")
	}

	next := ""
	if len(rows) > int(limit) {
		rows = rows[:limit]
		next = encodePageToken(tokenKindSetlists, rows[len(rows)-1].ID.String())
	}

	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	itemsBySetlist, err := loadSetlistItems(ctx, q, ids)
	if err != nil {
		return nil, toConnectError(err, "listing setlists")
	}

	setlists := make([]*setlistv1.Setlist, 0, len(rows))
	for _, row := range rows {
		setlists = append(setlists, setlistToProto(row, itemsBySetlist[row.ID]))
	}

	return connect.NewResponse(&setlistv1.ListSetlistsResponse{
		Setlists:      setlists,
		NextPageToken: next,
	}), nil
}

// UpdateSetlist updates name, target duration and the template flag — never
// items (spec §6.2).
//
// It bumps version like every other mutation, so a rename landing between a
// client's GetSetlist and its ReorderSetlist correctly invalidates the
// reorder: the name and the item list are one optimistic-concurrency unit.
func (s *SetlistService) UpdateSetlist(
	ctx context.Context,
	req *connect.Request[setlistv1.UpdateSetlistRequest],
) (*connect.Response[setlistv1.UpdateSetlistResponse], error) {
	msg := req.Msg

	setlistID, err := parseUUID("setlist_id", msg.GetSetlistId())
	if err != nil {
		return nil, err
	}

	var name *string
	if msg.Name != nil {
		trimmed := strings.TrimSpace(*msg.Name)
		if trimmed == "" {
			return nil, invalidArgument("name", "name must not be blank")
		}
		name = &trimmed
	}

	var (
		row   store.Setlist
		items map[uuid.UUID][]*setlistv1.SetlistItem
	)
	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		// No explicit row lock: a bare UPDATE takes one, so this already
		// orders against a concurrent ReorderSetlist rather than interleaving
		// with it. Zero rows is the only "does not exist" signal needed.
		var err error
		row, err = q.UpdateSetlist(ctx, store.UpdateSetlistParams{
			ID:                setlistID,
			Name:              name,
			TargetDurationSec: msg.TargetDurationSec,
			IsTemplate:        msg.IsTemplate,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("setlist_id", "setlist not found")
			}
			return fmt.Errorf("updating setlist: %w", err)
		}

		// Read inside the transaction, under the UPDATE's row lock, so the
		// response cannot show items a concurrent reorder wrote after this
		// one committed.
		items, err = loadSetlistItems(ctx, q, []uuid.UUID{setlistID})
		return err
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "updating setlist")
	}

	return connect.NewResponse(&setlistv1.UpdateSetlistResponse{
		Setlist: setlistToProto(row, items[setlistID]),
	}), nil
}

// DeleteSetlist deletes a setlist and its items. Bits are untouched, and any
// show pointing at it keeps its record — shows.setlist_id is ON DELETE SET
// NULL because a show outlives the plan it was built from (spec §4.1).
func (s *SetlistService) DeleteSetlist(
	ctx context.Context,
	req *connect.Request[setlistv1.DeleteSetlistRequest],
) (*connect.Response[setlistv1.DeleteSetlistResponse], error) {
	setlistID, err := parseUUID("setlist_id", req.Msg.GetSetlistId())
	if err != nil {
		return nil, err
	}

	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		// Items first: setlist_items.setlist_id is ON DELETE RESTRICT, so the
		// parent delete fails while any child remains.
		if err := q.DeleteSetlistItems(ctx, setlistID); err != nil {
			return fmt.Errorf("deleting setlist items: %w", err)
		}
		deleted, err := q.DeleteSetlist(ctx, setlistID)
		if err != nil {
			return fmt.Errorf("deleting setlist: %w", err)
		}
		if deleted == 0 {
			return notFound("setlist_id", "setlist not found")
		}
		return nil
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "deleting setlist")
	}

	return connect.NewResponse(&setlistv1.DeleteSetlistResponse{}), nil
}

// ReorderSetlist replaces the complete ordered item collection. Adding and
// removing a bit are the same operation as reordering, which is what makes
// drag-and-drop a single idempotent call (spec §6.4).
func (s *SetlistService) ReorderSetlist(
	ctx context.Context,
	req *connect.Request[setlistv1.ReorderSetlistRequest],
) (*connect.Response[setlistv1.ReorderSetlistResponse], error) {
	msg := req.Msg

	setlistID, err := parseUUID("setlist_id", msg.GetSetlistId())
	if err != nil {
		return nil, err
	}

	var (
		row   store.Setlist
		items map[uuid.UUID][]*setlistv1.SetlistItem
	)
	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		// The lock is what makes the check-then-write safe: two concurrent
		// drags could otherwise both read version 4, both pass, and interleave
		// their delete/insert pairs.
		current, err := q.GetSetlistForUpdate(ctx, setlistID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("setlist_id", "setlist not found")
			}
			return fmt.Errorf("locking setlist: %w", err)
		}

		if current.Version != msg.GetExpectedVersion() {
			return failedPrecondition("expected_version", fmt.Sprintf(
				"setlist has changed since it was loaded (expected version %d, current %d)",
				msg.GetExpectedVersion(), current.Version))
		}

		bitIDs, err := validateReorderBitIDs(ctx, q, msg.GetItems())
		if err != nil {
			return err
		}

		rows, err := newSetlistItemRows(setlistID, msg.GetItems(), bitIDs)
		if err != nil {
			return err
		}

		if err := q.DeleteSetlistItems(ctx, setlistID); err != nil {
			return fmt.Errorf("clearing setlist items: %w", err)
		}
		if _, err := q.InsertSetlistItems(ctx, rows); err != nil {
			return fmt.Errorf("inserting setlist items: %w", err)
		}

		row, err = q.BumpSetlistVersion(ctx, setlistID)
		if err != nil {
			return fmt.Errorf("bumping setlist version: %w", err)
		}

		items, err = loadSetlistItems(ctx, q, []uuid.UUID{setlistID})
		return err
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "reordering setlist")
	}

	return connect.NewResponse(&setlistv1.ReorderSetlistResponse{
		Setlist: setlistToProto(row, items[setlistID]),
	}), nil
}

// DuplicateSetlist copies a setlist and its items. The copy starts at version
// 1 with its own item ids; the bits themselves are shared, not cloned.
func (s *SetlistService) DuplicateSetlist(
	ctx context.Context,
	req *connect.Request[setlistv1.DuplicateSetlistRequest],
) (*connect.Response[setlistv1.DuplicateSetlistResponse], error) {
	msg := req.Msg

	sourceID, err := parseUUID("setlist_id", msg.GetSetlistId())
	if err != nil {
		return nil, err
	}

	var name *string
	if msg.Name != nil {
		trimmed := strings.TrimSpace(*msg.Name)
		if trimmed == "" {
			return nil, invalidArgument("name", "name must not be blank")
		}
		name = &trimmed
	}

	copyID, err := newID()
	if err != nil {
		return nil, internalError("duplicating setlist", err)
	}
	now := clock.FromContext(ctx).Now().UTC()

	var (
		row   store.Setlist
		items map[uuid.UUID][]*setlistv1.SetlistItem
	)
	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		// FOR UPDATE on the SOURCE, which a concurrent ReorderSetlist also
		// holds for its whole transaction. Without it the setlist row and its
		// items could be read either side of that reorder's commit, and the
		// copy would be a set that never existed.
		source, err := q.GetSetlistForUpdate(ctx, sourceID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("setlist_id", "setlist not found")
			}
			return fmt.Errorf("locking setlist: %w", err)
		}

		sourceItems, err := q.ListSetlistItemsForSetlists(ctx, []uuid.UUID{sourceID})
		if err != nil {
			return fmt.Errorf("loading setlist items: %w", err)
		}
		if len(sourceItems) > maxSetlistItems {
			return failedPrecondition("setlist_id", fmt.Sprintf(
				"setlist has %d items; the limit is %d", len(sourceItems), maxSetlistItems))
		}

		copyName := derivedCopyName(source.Name)
		if name != nil {
			copyName = *name
		}

		row, err = q.CreateSetlist(ctx, store.CreateSetlistParams{
			ID:                copyID,
			Name:              copyName,
			TargetDurationSec: source.TargetDurationSec,
			IsTemplate:        source.IsTemplate,
			CreatedAt:         now,
		})
		if err != nil {
			return fmt.Errorf("inserting setlist copy: %w", err)
		}

		rows := make([]store.InsertSetlistItemsParams, 0, len(sourceItems))
		for _, item := range sourceItems {
			itemID, err := newID()
			if err != nil {
				return fmt.Errorf("generating item id: %w", err)
			}
			rows = append(rows, store.InsertSetlistItemsParams{
				ID:        itemID,
				SetlistID: copyID,
				BitID:     item.SetlistItem.BitID,
				// Copied verbatim: the source's positions are already 1..n
				// and contiguous, because they only ever come from a reorder.
				Position: item.SetlistItem.Position,
				Note:     item.SetlistItem.Note,
			})
		}
		if _, err := q.InsertSetlistItems(ctx, rows); err != nil {
			return fmt.Errorf("inserting setlist copy items: %w", err)
		}

		items, err = loadSetlistItems(ctx, q, []uuid.UUID{copyID})
		return err
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "duplicating setlist")
	}

	return connect.NewResponse(&setlistv1.DuplicateSetlistResponse{
		Setlist: setlistToProto(row, items[copyID]),
	}), nil
}

// loadSetlistItems returns items keyed by setlist, each carrying its bit with
// that bit's full tag set. Two queries regardless of how many setlists are
// asked for; there is no per-setlist item query and no per-bit tag query.
//
// It takes a *store.Queries rather than the Store so mutating handlers can
// call it inside their transaction and read their own writes under the lock
// they already hold.
func loadSetlistItems(
	ctx context.Context,
	q *store.Queries,
	setlistIDs []uuid.UUID,
) (map[uuid.UUID][]*setlistv1.SetlistItem, error) {
	if len(setlistIDs) == 0 {
		return nil, nil
	}

	rows, err := q.ListSetlistItemsForSetlists(ctx, setlistIDs)
	if err != nil {
		return nil, fmt.Errorf("loading setlist items: %w", err)
	}

	// Deduplicated: the same bit can sit on several setlists in one page, and
	// asking for its tags once per appearance would undo the batching.
	seen := make(map[uuid.UUID]struct{}, len(rows))
	bitIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.Bit.ID]; ok {
			continue
		}
		seen[row.Bit.ID] = struct{}{}
		bitIDs = append(bitIDs, row.Bit.ID)
	}

	tagsByBit := map[uuid.UUID][]*setlistv1.Tag{}
	if len(bitIDs) > 0 {
		tagRows, err := q.ListTagsForBits(ctx, bitIDs)
		if err != nil {
			return nil, fmt.Errorf("loading tags for setlist items: %w", err)
		}
		tagsByBit = groupTagsByBit(tagRows)
	}

	items, err := groupSetlistItems(rows, tagsByBit)
	if err != nil {
		return nil, fmt.Errorf("loading setlist items: %w", err)
	}
	return items, nil
}

// validateReorderBitIDs resolves the request's bit ids, returning an
// invalid_argument naming the FIRST unknown one in REQUEST order so the error
// is deterministic and assertable.
//
// Resolving explicitly, rather than leaning on the FK's 23503, is the only way
// to produce an indexed field path — and it happens before the delete half of
// the replace, so an unknown bit rolls nothing back.
//
// Archived bits pass. They must: a reorder resends the whole collection, and
// rejecting them would make the first drag on a setlist containing one
// impossible to save (spec §4.1).
func validateReorderBitIDs(
	ctx context.Context,
	q *store.Queries,
	items []*setlistv1.ReorderSetlistItem,
) ([]uuid.UUID, error) {
	if len(items) == 0 {
		return nil, nil
	}

	parsed := make([]uuid.UUID, 0, len(items))
	for i, item := range items {
		id, err := parseUUID(fmt.Sprintf("items[%d].bit_id", i), item.GetBitId())
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, id)
	}

	rows, err := q.ListExistingBitIDs(ctx, parsed)
	if err != nil {
		return nil, fmt.Errorf("loading bits: %w", err)
	}
	found := make(map[uuid.UUID]struct{}, len(rows))
	for _, id := range rows {
		found[id] = struct{}{}
	}
	// Membership, not a length comparison: this stays correct even if the
	// proto's repeated.unique CEL rule on items is ever relaxed.
	for i, id := range parsed {
		if _, ok := found[id]; !ok {
			return nil, invalidArgument(
				fmt.Sprintf("items[%d].bit_id", i), "bit does not exist")
		}
	}
	return parsed, nil
}

// newSetlistItemRows builds the insert set for a replace. Position is the list
// index, 1-based — the only place positions are ever assigned, which is why
// they are always contiguous.
func newSetlistItemRows(
	setlistID uuid.UUID,
	items []*setlistv1.ReorderSetlistItem,
	bitIDs []uuid.UUID,
) ([]store.InsertSetlistItemsParams, error) {
	rows := make([]store.InsertSetlistItemsParams, 0, len(items))
	for i, item := range items {
		id, err := newID()
		if err != nil {
			return nil, fmt.Errorf("generating item id: %w", err)
		}
		rows = append(rows, store.InsertSetlistItemsParams{
			ID:        id,
			SetlistID: setlistID,
			BitID:     bitIDs[i],
			Position:  int32(i + 1),
			// An unset note and a whitespace-only one are the same absence
			// (spec §6.6), and the list is a full replace, so a slot whose
			// note is omitted loses the one it had.
			Note: nullableText(item.Note),
		})
	}
	return rows, nil
}

// derivedCopyName is what DuplicateSetlist uses when the request names no
// copy. Truncation counts CODE POINTS, because that is what protovalidate's
// max_len counts — a byte-based cut would both overshoot the limit on ASCII
// and split a multi-byte rune on anything else.
func derivedCopyName(name string) string {
	const suffix = " (copy)"
	limit := 200 - len([]rune(suffix))

	runes := []rune(name)
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes) + suffix
}
