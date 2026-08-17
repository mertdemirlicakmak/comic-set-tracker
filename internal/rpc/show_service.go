package rpc

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// ShowService implements setlist.v1.ShowService, including the one-shot log
// flow (spec §6.5).
//
// DeleteShow exists but stops at the log: an unlogged show is a plan and a
// plan can be wrong (a mistyped date, a booking that fell through), while a
// logged show is the durable record. That is the same line shows.setlist_id's
// ON DELETE SET NULL draws — the plan can be deleted, what happened cannot.
type ShowService struct {
	store *store.Store
}

// NewShowService builds the service over an open store.
func NewShowService(st *store.Store) *ShowService { return &ShowService{store: st} }

var _ setlistv1connect.ShowServiceHandler = (*ShowService)(nil)

// The proto's cap on a log's entry collection, repeated here because the
// handler enforces it on a path protovalidate does not cover: the derived cut
// rows, which are added server-side after validation has run.
const maxPerformances = 400

func (s *ShowService) CreateShow(
	ctx context.Context,
	req *connect.Request[setlistv1.CreateShowRequest],
) (*connect.Response[setlistv1.CreateShowResponse], error) {
	msg := req.Msg

	venueID, err := parseUUID("venue_id", msg.GetVenueId())
	if err != nil {
		return nil, err
	}

	var setlistID *uuid.UUID
	if msg.SetlistId != nil {
		id, err := parseUUID("setlist_id", msg.GetSetlistId())
		if err != nil {
			return nil, err
		}
		setlistID = &id
	}

	date, err := dateToDB("date", msg.GetDate())
	if err != nil {
		return nil, err
	}

	showType, err := showTypeToDB(msg.GetShowType())
	if err != nil {
		return nil, invalidArgument("show_type", "must be a known show type")
	}

	audience, err := audienceToDB(msg.GetAudienceSizeBucket())
	if err != nil {
		return nil, invalidArgument("audience_size_bucket", "must be a known bucket")
	}

	id, err := newID()
	if err != nil {
		return nil, internalError("creating show", err)
	}

	row, err := s.store.Q().CreateShow(ctx, store.CreateShowParams{
		ID:                 id,
		VenueID:            venueID,
		SetlistID:          setlistID,
		Date:               date,
		ShowType:           showType,
		SlotDurationSec:    msg.GetSlotDurationSec(),
		AudienceSizeBucket: audience,
		Notes:              nullableText(msg.Notes),
	})
	if err != nil {
		return nil, toConnectError(err, "creating show")
	}

	show, err := showToProto(row)
	if err != nil {
		return nil, internalError("creating show", err)
	}
	return connect.NewResponse(&setlistv1.CreateShowResponse{Show: show}), nil
}

// GetShow returns a show and, once it has been logged, the log itself: the
// performance rows in position order plus the bits they name. A log nobody can
// read back is indistinguishable from one that was never written.
func (s *ShowService) GetShow(
	ctx context.Context,
	req *connect.Request[setlistv1.GetShowRequest],
) (*connect.Response[setlistv1.GetShowResponse], error) {
	showID, err := parseUUID("show_id", req.Msg.GetShowId())
	if err != nil {
		return nil, err
	}

	row, err := s.store.Q().GetShow(ctx, showID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFound("show_id", "show not found")
		}
		return nil, toConnectError(err, "loading show")
	}

	show, err := showToProto(row)
	if err != nil {
		return nil, internalError("loading show", err)
	}
	resp := &setlistv1.GetShowResponse{Show: show}

	// An unlogged show has no performance rows — LogShow writes them and
	// stamps the key in one transaction — so the two extra queries below are
	// skipped rather than run to learn nothing.
	if row.LogIdempotencyKey == nil {
		return connect.NewResponse(resp), nil
	}

	performances, err := s.store.Q().ListPerformancesForShow(ctx, showID)
	if err != nil {
		return nil, toConnectError(err, "loading show")
	}
	resp.Performances, err = performancesToProto(performances)
	if err != nil {
		return nil, internalError("loading show", err)
	}
	resp.Bits, err = s.bitsForPerformances(ctx, performances)
	if err != nil {
		return nil, toConnectError(err, "loading show")
	}

	return connect.NewResponse(resp), nil
}

// bitsForPerformances loads the bits a log names. Two queries for the whole
// log — the bits, then their tags — never one per row, the same rule ListBits
// follows.
//
// No de-duplication: performances is UNIQUE on (show_id, bit_id), so a bit
// appears at most once in a show's log by construction.
func (s *ShowService) bitsForPerformances(
	ctx context.Context,
	rows []store.Performance,
) ([]*setlistv1.Bit, error) {
	if len(rows) == 0 {
		return nil, nil
	}

	bitIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		bitIDs = append(bitIDs, row.BitID)
	}

	bitRows, err := s.store.Q().ListBitsByIDs(ctx, bitIDs)
	if err != nil {
		return nil, fmt.Errorf("loading logged bits: %w", err)
	}
	tagRows, err := s.store.Q().ListTagsForBits(ctx, bitIDs)
	if err != nil {
		return nil, fmt.Errorf("loading logged bits' tags: %w", err)
	}
	tagsByBit := groupTagsByBit(tagRows)

	bits := make([]*setlistv1.Bit, 0, len(bitRows))
	for _, row := range bitRows {
		bit, err := bitToProto(row, tagsByBit[row.ID])
		if err != nil {
			return nil, err
		}
		bits = append(bits, bit)
	}
	return bits, nil
}

// ListShows lists shows newest date first, filterable by venue and date range.
func (s *ShowService) ListShows(
	ctx context.Context,
	req *connect.Request[setlistv1.ListShowsRequest],
) (*connect.Response[setlistv1.ListShowsResponse], error) {
	msg := req.Msg

	after, err := decodeShowsCursor(msg.GetPageToken())
	if err != nil {
		return nil, err
	}

	params := store.ListShowsParams{}
	if after != nil {
		afterDate, err := dateToDB("page_token", after.Date)
		if err != nil {
			return nil, invalidArgument("page_token", "malformed page token")
		}
		params.AfterDate = afterDate
		params.AfterID = &after.ID
	}

	if msg.VenueId != nil {
		venueID, err := parseUUID("venue_id", msg.GetVenueId())
		if err != nil {
			return nil, err
		}
		params.VenueID = &venueID
	}
	if msg.FromDate != nil {
		from, err := dateToDB("from_date", msg.GetFromDate())
		if err != nil {
			return nil, err
		}
		params.FromDate = from
	}
	if msg.ToDate != nil {
		to, err := dateToDB("to_date", msg.GetToDate())
		if err != nil {
			return nil, err
		}
		params.ToDate = to
	}

	// An inverted range is accepted and returns nothing, which is what the SQL
	// would do anyway. Rejecting it would mean a date picker whose two halves
	// cannot be moved independently.
	limit := pageLimit(msg.GetPageSize())
	params.PageLimit = limit + 1

	rows, err := s.store.Q().ListShows(ctx, params)
	if err != nil {
		return nil, toConnectError(err, "listing shows")
	}

	next := ""
	if len(rows) > int(limit) {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeShowsCursor(dateToProto(last.Date), last.ID)
	}

	shows, err := showsToProto(rows)
	if err != nil {
		return nil, internalError("listing shows", err)
	}
	return connect.NewResponse(&setlistv1.ListShowsResponse{
		Shows:         shows,
		NextPageToken: next,
	}), nil
}

func (s *ShowService) UpdateShow(
	ctx context.Context,
	req *connect.Request[setlistv1.UpdateShowRequest],
) (*connect.Response[setlistv1.UpdateShowResponse], error) {
	msg := req.Msg

	showID, err := parseUUID("show_id", msg.GetShowId())
	if err != nil {
		return nil, err
	}

	params := store.UpdateShowParams{
		ID:              showID,
		SlotDurationSec: msg.SlotDurationSec,
		// UNSPECIFIED clears the bucket and an empty string clears the notes
		// (show.proto), so presence and value travel separately.
		SetAudience: msg.AudienceSizeBucket != nil,
		SetNotes:    msg.Notes != nil,
		Notes:       nullableText(msg.Notes),
	}

	if msg.VenueId != nil {
		venueID, err := parseUUID("venue_id", msg.GetVenueId())
		if err != nil {
			return nil, err
		}
		params.VenueID = &venueID
	}
	// Detaching is not supported in v1 (show.proto), so an absent setlist_id
	// means "leave it" and there is no way to spell "clear it".
	if msg.SetlistId != nil {
		setlistID, err := parseUUID("setlist_id", msg.GetSetlistId())
		if err != nil {
			return nil, err
		}
		params.SetlistID = &setlistID
	}
	if msg.Date != nil {
		date, err := dateToDB("date", msg.GetDate())
		if err != nil {
			return nil, err
		}
		params.Date = date
	}
	if msg.ShowType != nil {
		showType, err := showTypeToDB(msg.GetShowType())
		if err != nil {
			return nil, invalidArgument("show_type", "must be a known show type")
		}
		params.ShowType = &showType
	}
	if msg.AudienceSizeBucket != nil {
		audience, err := audienceToDB(msg.GetAudienceSizeBucket())
		if err != nil {
			return nil, invalidArgument("audience_size_bucket", "must be a known bucket")
		}
		params.AudienceSizeBucket = audience
	}

	row, err := s.store.Q().UpdateShow(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFound("show_id", "show not found")
		}
		return nil, toConnectError(err, "updating show")
	}

	show, err := showToProto(row)
	if err != nil {
		return nil, internalError("updating show", err)
	}
	return connect.NewResponse(&setlistv1.UpdateShowResponse{Show: show}), nil
}

// DeleteShow deletes a show that was never logged. A logged one is refused:
// the log is the record of a night, and v1 has no way to write it a second
// time (spec §6.5), so deleting it would be a hole nothing could fill.
//
// The check and the delete share the row lock LogShow takes, which is what
// stops a log landing between them — without it a set could be logged from the
// parking lot at the same moment the show it belongs to is deleted from a
// laptop, and the delete would win against a show that had just become a
// record.
func (s *ShowService) DeleteShow(
	ctx context.Context,
	req *connect.Request[setlistv1.DeleteShowRequest],
) (*connect.Response[setlistv1.DeleteShowResponse], error) {
	showID, err := parseUUID("show_id", req.Msg.GetShowId())
	if err != nil {
		return nil, err
	}

	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		current, err := q.GetShowForUpdate(ctx, showID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("show_id", "show not found")
			}
			return fmt.Errorf("locking show: %w", err)
		}
		if current.LogIdempotencyKey != nil {
			return failedPrecondition("show_id",
				"this show is logged; a logged night is the record and v1 cannot delete it")
		}

		deleted, err := q.DeleteShow(ctx, showID)
		if err != nil {
			return fmt.Errorf("deleting show: %w", err)
		}
		if deleted == 0 {
			// Unreachable: the lock above holds the row for this transaction.
			return fmt.Errorf("show %s vanished between the lock and the delete", showID)
		}
		return nil
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "deleting show")
	}

	return connect.NewResponse(&setlistv1.DeleteShowResponse{}), nil
}

// LogShow atomically records what happened at a show (spec §6.5).
//
// The three rules that make this more than an insert:
//
//   - Versions are snapshotted HERE, from each bit's current_version_id. The
//     client never sends bit_version_id, so a stale mobile client cannot
//     attribute a performance to the wrong version.
//   - Entries list performed bits only. Setlist members absent from them are
//     written as cut — derived, never sent. In the UI this falls out of an
//     untapped row (spec §7.2).
//   - One log per show. A second call with the SAME idempotency_key replays
//     the stored log; any other key is failed_precondition. That distinction
//     is what makes the mobile retry queue safe.
func (s *ShowService) LogShow(
	ctx context.Context,
	req *connect.Request[setlistv1.LogShowRequest],
) (*connect.Response[setlistv1.LogShowResponse], error) {
	msg := req.Msg

	showID, err := parseUUID("show_id", msg.GetShowId())
	if err != nil {
		return nil, err
	}
	setlistID, err := parseUUID("setlist_id", msg.GetSetlistId())
	if err != nil {
		return nil, err
	}

	var (
		show         store.Show
		performances []store.Performance
	)
	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		// The lock is what makes the check-then-write safe. Two retries of the
		// same submission arriving together would otherwise both read a NULL
		// key and both insert; the UNIQUE constraints would catch it as a
		// 23505, but a 500 is not what a retry queue has earned.
		current, err := q.GetShowForUpdate(ctx, showID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("show_id", "show not found")
			}
			return fmt.Errorf("locking show: %w", err)
		}

		if current.LogIdempotencyKey != nil {
			if *current.LogIdempotencyKey != msg.GetIdempotencyKey() {
				return failedPrecondition("show_id",
					"this show has already been logged; correcting a log arrives in v1.5")
			}
			// Same key: this is a retry of a submission that landed. Replay
			// the stored log rather than rejecting it — the phone has no way
			// to know its first attempt succeeded.
			show = current
			performances, err = q.ListPerformancesForShow(ctx, showID)
			if err != nil {
				return fmt.Errorf("loading performances: %w", err)
			}
			return nil
		}

		rows, err := s.buildPerformances(ctx, q, showID, setlistID, msg.GetEntries())
		if err != nil {
			return err
		}
		if _, err := q.InsertPerformances(ctx, rows); err != nil {
			return fmt.Errorf("inserting performances: %w", err)
		}

		// The logged setlist overrides the planned one (spec §4.1), and the
		// idempotency key is stamped in the same statement so a show can never
		// be marked logged without recording which key did it.
		show, err = q.AttachShowSetlist(ctx, store.AttachShowSetlistParams{
			ID:                showID,
			SetlistID:         &setlistID,
			LogIdempotencyKey: ptr(msg.GetIdempotencyKey()),
		})
		if err != nil {
			return fmt.Errorf("attaching setlist: %w", err)
		}

		performances, err = q.ListPerformancesForShow(ctx, showID)
		if err != nil {
			return fmt.Errorf("loading performances: %w", err)
		}
		return nil
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "logging show")
	}

	showMsg, err := showToProto(show)
	if err != nil {
		return nil, internalError("logging show", err)
	}
	performanceMsgs, err := performancesToProto(performances)
	if err != nil {
		return nil, internalError("logging show", err)
	}
	return connect.NewResponse(&setlistv1.LogShowResponse{
		Show:         showMsg,
		Performances: performanceMsgs,
	}), nil
}

// buildPerformances turns the setlist plus the performed entries into the
// complete row set: every setlist member at its setlist position, cut unless
// it was performed, followed by any off-setlist bits in entry order.
func (s *ShowService) buildPerformances(
	ctx context.Context,
	q *store.Queries,
	showID, setlistID uuid.UUID,
	entries []*setlistv1.LogEntry,
) ([]store.InsertPerformancesParams, error) {
	if _, err := q.GetSetlist(ctx, setlistID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFound("setlist_id", "setlist not found")
		}
		return nil, fmt.Errorf("loading setlist: %w", err)
	}

	items, err := q.ListSetlistItemsForSetlists(ctx, []uuid.UUID{setlistID})
	if err != nil {
		return nil, fmt.Errorf("loading setlist items: %w", err)
	}

	// Entries indexed by bit, and the request order kept: off-setlist bits
	// take positions after the setlist's, in the order they were sent.
	performed := make(map[uuid.UUID]*setlistv1.LogEntry, len(entries))
	order := make([]uuid.UUID, 0, len(entries))
	for i, entry := range entries {
		bitID, err := parseUUID(fmt.Sprintf("entries[%d].bit_id", i), entry.GetBitId())
		if err != nil {
			return nil, err
		}
		performed[bitID] = entry
		order = append(order, bitID)
	}

	onSetlist := make(map[uuid.UUID]struct{}, len(items))
	bitIDs := make([]uuid.UUID, 0, len(items)+len(order))
	for _, item := range items {
		onSetlist[item.SetlistItem.BitID] = struct{}{}
		bitIDs = append(bitIDs, item.SetlistItem.BitID)
	}
	for _, bitID := range order {
		if _, ok := onSetlist[bitID]; !ok {
			bitIDs = append(bitIDs, bitID)
		}
	}

	if len(bitIDs) > maxPerformances {
		return nil, failedPrecondition("entries", fmt.Sprintf(
			"a log covers %d bits; the limit is %d", len(bitIDs), maxPerformances))
	}

	versions, err := s.snapshotVersions(ctx, q, bitIDs, order)
	if err != nil {
		return nil, err
	}

	rows := make([]store.InsertPerformancesParams, 0, len(bitIDs))
	add := func(bitID uuid.UUID, position int32, entry *setlistv1.LogEntry) error {
		id, err := newID()
		if err != nil {
			return fmt.Errorf("generating performance id: %w", err)
		}

		// Cut is the DERIVED outcome: a setlist member with no entry. It is
		// written from the constant rather than through outcomeToDB, which
		// rejects CUT on purpose.
		outcome := outcomeCut
		var actual *int32
		if entry != nil {
			outcome, err = outcomeToDB(entry.GetOutcome())
			if err != nil {
				return invalidArgument("entries", "must be a known outcome")
			}
			actual = entry.ActualDurationSec
		}

		rows = append(rows, store.InsertPerformancesParams{
			ID:                id,
			ShowID:            showID,
			BitID:             bitID,
			BitVersionID:      versions[bitID],
			Position:          position,
			Outcome:           outcome,
			ActualDurationSec: actual,
			// No note on the wire: LogEntry has no note field, because §7.2
			// requires no free text in a 60-second flow.
			Note: nil,
		})
		return nil
	}

	// Setlist members first, at their own positions — cut rows included, so
	// position is the setlist position exactly as spec §6.5 says.
	for _, item := range items {
		bitID := item.SetlistItem.BitID
		if err := add(bitID, item.SetlistItem.Position, performed[bitID]); err != nil {
			return nil, err
		}
	}

	// Then the off-setlist bits: material inserted on the fly, appended after
	// the setlist's highest position rather than renumbering anything.
	next := int32(len(items))
	for _, bitID := range order {
		if _, ok := onSetlist[bitID]; ok {
			continue
		}
		next++
		if err := add(bitID, next, performed[bitID]); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

// snapshotVersions reads each bit's current version (spec §6.5). A bit that
// resolves to nothing is reported against the entry that named it, so an
// unknown bit id is invalid_argument on a field path rather than a 23503.
func (s *ShowService) snapshotVersions(
	ctx context.Context,
	q *store.Queries,
	bitIDs []uuid.UUID,
	entryOrder []uuid.UUID,
) (map[uuid.UUID]uuid.UUID, error) {
	if len(bitIDs) == 0 {
		return nil, nil
	}

	rows, err := q.ListCurrentVersionsForBits(ctx, bitIDs)
	if err != nil {
		return nil, fmt.Errorf("snapshotting bit versions: %w", err)
	}
	versions := make(map[uuid.UUID]uuid.UUID, len(rows))
	for _, row := range rows {
		versions[row.BitID] = row.VersionID
	}

	// Entries are checked FIRST, and in request order, so the error names the
	// index the client sent rather than whichever setlist row happened to be
	// missing. A setlist member that cannot resolve is a broken invariant, not
	// user input, so it surfaces as internal.
	for i, bitID := range entryOrder {
		if _, ok := versions[bitID]; !ok {
			return nil, invalidArgument(
				fmt.Sprintf("entries[%d].bit_id", i), "bit does not exist")
		}
	}
	for _, bitID := range bitIDs {
		if _, ok := versions[bitID]; !ok {
			return nil, fmt.Errorf(
				"setlist bit %s has no current version", bitID)
		}
	}
	return versions, nil
}

func ptr[T any](v T) *T { return &v }
