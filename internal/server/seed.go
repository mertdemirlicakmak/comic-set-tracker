package server

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	testv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/test/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/clock"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// The storage vocabulary, spelled out rather than exported from internal/rpc:
// a fixture speaks the database's language on purpose, and a wrong word here
// fails the seed test immediately.
const (
	seedStatusDraft  = "draft"
	seedStatusActive = "active"
	seedRoomBar      = "bar"
	seedShowSolo     = "solo"
)

// A fixture writes one named world through the store's queries — never raw
// SQL — and registers every created ID under a stable handle. Compiled in,
// not read from files: the compiler and the sqlc drift check see it.
type fixture func(ctx context.Context, q *store.Queries, now time.Time, ids map[string]string) error

var fixtures = map[string]fixture{
	"basic": seedBasic,
}

func fixtureNames() []string {
	names := make([]string, 0, len(fixtures))
	for name := range fixtures {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Seed loads a named fixture inside one transaction and returns the created
// IDs keyed by fixture-defined handle (spec §9). It does not reset first —
// the test repo composes Reset + Seed, so layered fixtures stay possible.
func (s *testService) Seed(
	ctx context.Context,
	req *connect.Request[testv1.SeedRequest],
) (*connect.Response[testv1.SeedResponse], error) {
	if s.store == nil {
		return nil, connect.NewError(
			connect.CodeFailedPrecondition,
			errors.New("test service has no database"),
		)
	}

	name := req.Msg.GetFixture()
	build, ok := fixtures[name]
	if !ok {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			fmt.Errorf("unknown fixture %q; known fixtures: %v", name, fixtureNames()),
		)
	}

	now := clock.FromContext(ctx).Now().UTC()
	ids := map[string]string{}
	if err := s.store.InTx(ctx, func(q *store.Queries) error {
		return build(ctx, q, now, ids)
	}); err != nil {
		// CreateTag's ON CONFLICT DO NOTHING surfaces as ErrNoRows: the
		// fixture's tag already exists, so this database is not clean.
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(
				connect.CodeFailedPrecondition,
				fmt.Errorf("fixture %q collides with existing data — call Reset first: %w", name, err),
			)
		}
		return nil, connect.NewError(
			connect.CodeInternal,
			fmt.Errorf("seeding %q: %w", name, err),
		)
	}

	return connect.NewResponse(&testv1.SeedResponse{CreatedIds: ids}), nil
}

// seedID mints a UUIDv7 and registers it under the handle in one move, so a
// created row and its handle can never drift apart.
func seedID(ids map[string]string, handle string) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generating id for %s: %w", handle, err)
	}
	ids[handle] = id.String()
	return id, nil
}

// seedBit inserts a bit and one version per body, last one current, versions
// handled as {handle}_v1, {handle}_v2, … Status is written directly: the
// product API only creates drafts (spec §4.1), but a fixture exists to place
// the world in a state, not to replay the journey there.
func seedBit(
	ctx context.Context,
	q *store.Queries,
	ids map[string]string,
	now time.Time,
	handle, title string,
	premise *string,
	durationSec int32,
	status string,
	bodies ...string,
) (uuid.UUID, error) {
	bitID, err := seedID(ids, handle)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := q.CreateBit(ctx, store.CreateBitParams{
		ID:                   bitID,
		Title:                title,
		Premise:              premise,
		EstimatedDurationSec: durationSec,
		Status:               status,
		CreatedAt:            now,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("inserting bit %s: %w", handle, err)
	}

	for i, body := range bodies {
		versionID, err := seedID(ids, fmt.Sprintf("%s_v%d", handle, i+1))
		if err != nil {
			return uuid.Nil, err
		}
		var note *string
		if i > 0 {
			n := "revised"
			note = &n
		}
		version, err := q.InsertNextBitVersion(ctx, store.InsertNextBitVersionParams{
			ID:        versionID,
			BitID:     bitID,
			Body:      body,
			Note:      note,
			CreatedAt: now,
		})
		if err != nil {
			return uuid.Nil, fmt.Errorf("inserting %s version %d: %w", handle, i+1, err)
		}
		if _, err := q.SetBitCurrentVersion(ctx, store.SetBitCurrentVersionParams{
			ID:               bitID,
			CurrentVersionID: &version.ID,
		}); err != nil {
			return uuid.Nil, fmt.Errorf("pointing %s at version %d: %w", handle, i+1, err)
		}
	}
	return bitID, nil
}

// seedBasic is the whole object graph once over: two active bits (one
// twice-versioned and tagged, one plain), a draft bit outside any setlist, a
// setlist of the two active bits, a venue, and an UNLOGGED show planned
// against that setlist. Logging is deliberately absent — the test repo
// exercises LogShow through the product API, and a fixture that pre-baked
// its output would re-implement the server.
func seedBasic(ctx context.Context, q *store.Queries, now time.Time, ids map[string]string) error {
	tagID, err := seedID(ids, "tag_crowdwork")
	if err != nil {
		return err
	}
	if _, err := q.CreateTag(ctx, store.CreateTagParams{
		ID:        tagID,
		Name:      "crowdwork",
		CreatedAt: now,
	}); err != nil {
		return fmt.Errorf("inserting tag: %w", err)
	}

	venueID, err := seedID(ids, "venue_basement")
	if err != nil {
		return err
	}
	if _, err := q.CreateVenue(ctx, store.CreateVenueParams{
		ID:       venueID,
		Name:     "The Basement",
		City:     "Kadıköy",
		RoomType: seedRoomBar,
		Notes:    nil,
	}); err != nil {
		return fmt.Errorf("inserting venue: %w", err)
	}

	premise := "Everyone is a suspect except me"
	openerID, err := seedBit(ctx, q, ids, now,
		"bit_opener", "Airport security", &premise, 90, seedStatusActive,
		"Airport security opener, as performed.")
	if err != nil {
		return err
	}
	closerID, err := seedBit(ctx, q, ids, now,
		"bit_closer", "Landlord voicemail", nil, 240, seedStatusActive,
		"Voicemail closer, first draft.",
		"Voicemail closer, tightened after the basement gig.")
	if err != nil {
		return err
	}
	if _, err := seedBit(ctx, q, ids, now,
		"bit_draft", "Untested premise", nil, 0, seedStatusDraft,
		"A rough idea nobody has heard yet."); err != nil {
		return err
	}

	if err := q.InsertBitTags(ctx, store.InsertBitTagsParams{
		BitID:  closerID,
		TagIds: []uuid.UUID{tagID},
	}); err != nil {
		return fmt.Errorf("tagging closer: %w", err)
	}

	setlistID, err := seedID(ids, "setlist_friday")
	if err != nil {
		return err
	}
	if _, err := q.CreateSetlist(ctx, store.CreateSetlistParams{
		ID:                setlistID,
		Name:              "Friday ten",
		TargetDurationSec: 600,
		IsTemplate:        false,
		CreatedAt:         now,
	}); err != nil {
		return fmt.Errorf("inserting setlist: %w", err)
	}

	items := make([]store.InsertSetlistItemsParams, 0, 2)
	for i, entry := range []struct {
		handle string
		bitID  uuid.UUID
	}{
		{"setlist_item_opener", openerID},
		{"setlist_item_closer", closerID},
	} {
		itemID, err := seedID(ids, entry.handle)
		if err != nil {
			return err
		}
		items = append(items, store.InsertSetlistItemsParams{
			ID:        itemID,
			SetlistID: setlistID,
			BitID:     entry.bitID,
			// Positions are 1-based (setlist_items_position_check).
			Position: int32(i + 1),
			Note:     nil,
		})
	}
	if n, err := q.InsertSetlistItems(ctx, items); err != nil {
		return fmt.Errorf("inserting setlist items: %w", err)
	} else if n != int64(len(items)) {
		return fmt.Errorf("inserting setlist items: %d of %d rows", n, len(items))
	}

	showID, err := seedID(ids, "show_next")
	if err != nil {
		return err
	}
	if _, err := q.CreateShow(ctx, store.CreateShowParams{
		ID:        showID,
		VenueID:   venueID,
		SetlistID: &setlistID,
		// A civil date, from the injected clock's day (spec §4.1).
		Date:               pgtype.Date{Time: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), Valid: true},
		ShowType:           seedShowSolo,
		SlotDurationSec:    600,
		AudienceSizeBucket: nil,
		Notes:              nil,
	}); err != nil {
		return fmt.Errorf("inserting show: %w", err)
	}

	return nil
}
