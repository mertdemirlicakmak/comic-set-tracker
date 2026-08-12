package rpc

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/clock"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/diff"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// BitService implements setlist.v1.BitService.
//
// It does NOT embed UnimplementedBitServiceHandler: embedding means a typo
// (Getbit) compiles and silently serves Unimplemented forever.
// ListBitPerformances is written out below instead.
type BitService struct {
	store *store.Store
}

// NewBitService builds the service over an open store.
func NewBitService(st *store.Store) *BitService { return &BitService{store: st} }

var _ setlistv1connect.BitServiceHandler = (*BitService)(nil)

// CreateBit creates a bit and its BitVersion 1 in one transaction.
func (s *BitService) CreateBit(
	ctx context.Context,
	req *connect.Request[setlistv1.CreateBitRequest],
) (*connect.Response[setlistv1.CreateBitResponse], error) {
	msg := req.Msg

	// protovalidate's min_len 1 passes "   ", and an all-whitespace title
	// would come back out violating the same rule on the response.
	title := strings.TrimSpace(msg.GetTitle())
	if title == "" {
		return nil, invalidArgument("title", "title must not be blank")
	}

	bitID, err := newID()
	if err != nil {
		return nil, internalError("creating bit", err)
	}
	versionID, err := newID()
	if err != nil {
		return nil, internalError("creating bit", err)
	}

	// One Now per request: bits.created_at and bit_versions.created_at are the
	// same instant for a bit and its version 1, which is what a reader expects.
	now := clock.FromContext(ctx).Now().UTC()

	var (
		bit  store.Bit
		tags []store.Tag
	)
	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		var err error
		// Resolved before any write, so an unknown tag rolls nothing back and
		// the error can name the offending index.
		tags, err = validateTagIDs(ctx, q, msg.GetTagIds())
		if err != nil {
			return err
		}

		if _, err := q.CreateBit(ctx, store.CreateBitParams{
			ID:                   bitID,
			Title:                title,
			Premise:              nullableText(msg.Premise),
			EstimatedDurationSec: msg.GetEstimatedDurationSec(),
			// Spec §4.1: the create form captures material, it does not
			// classify it. Promotion is an UpdateBit.
			Status:    statusDraft,
			CreatedAt: now,
		}); err != nil {
			return fmt.Errorf("inserting bit: %w", err)
		}

		version, err := q.InsertNextBitVersion(ctx, store.InsertNextBitVersionParams{
			ID:        versionID,
			BitID:     bitID,
			Body:      msg.GetBody(),
			Note:      nil,
			CreatedAt: now,
		})
		if err != nil {
			return fmt.Errorf("inserting bit version: %w", err)
		}

		bit, err = q.SetBitCurrentVersion(ctx, store.SetBitCurrentVersionParams{
			ID:               bitID,
			CurrentVersionID: &version.ID,
		})
		if err != nil {
			return fmt.Errorf("pointing bit at its first version: %w", err)
		}

		return insertTags(ctx, q, bitID, tags)
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "creating bit")
	}

	proto, err := bitToProto(bit, tagsToProto(tags))
	if err != nil {
		return nil, internalError("creating bit", err)
	}
	return connect.NewResponse(&setlistv1.CreateBitResponse{Bit: proto}), nil
}

// GetBit returns a bit and the version current_version_id points at, so the
// detail screen needs no second round trip for the body (spec §6.6).
func (s *BitService) GetBit(
	ctx context.Context,
	req *connect.Request[setlistv1.GetBitRequest],
) (*connect.Response[setlistv1.GetBitResponse], error) {
	bitID, err := parseUUID("bit_id", req.Msg.GetBitId())
	if err != nil {
		return nil, err
	}

	row, err := s.store.Q().GetBitWithCurrentVersion(ctx, bitID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, toConnectError(err, "loading bit")
		}
		// The join found nothing. Either the bit is absent — not_found — or
		// it exists with a dangling current_version_id, which is corruption
		// and must not be reported as a missing bit.
		exists, existsErr := s.store.Q().BitExists(ctx, bitID)
		if existsErr != nil {
			return nil, toConnectError(existsErr, "loading bit")
		}
		if !exists {
			return nil, notFound("bit_id", "bit not found")
		}
		return nil, internalError("loading bit",
			fmt.Errorf("bit %s has no current version", bitID))
	}

	tags, err := tagsForBit(ctx, s.store.Q(), bitID)
	if err != nil {
		return nil, toConnectError(err, "loading bit")
	}

	bit, err := bitToProto(row.Bit, tags)
	if err != nil {
		return nil, internalError("loading bit", err)
	}
	return connect.NewResponse(&setlistv1.GetBitResponse{
		Bit:            bit,
		CurrentVersion: bitVersionToProto(row.BitVersion),
	}), nil
}

// ListBits lists bits newest-inserted first, filterable by status and by a set
// of tags a bit must carry ALL of. Archived bits are hidden unless asked for.
func (s *BitService) ListBits(
	ctx context.Context,
	req *connect.Request[setlistv1.ListBitsRequest],
) (*connect.Response[setlistv1.ListBitsResponse], error) {
	msg := req.Msg

	after, err := decodeBitsCursor(msg.GetPageToken())
	if err != nil {
		return nil, err
	}

	// UNSPECIFIED means "every status", not "the zero status".
	var status *string
	if msg.GetStatus() != setlistv1.BitStatus_BIT_STATUS_UNSPECIFIED {
		s, err := bitStatusToDB(msg.GetStatus())
		if err != nil {
			return nil, invalidArgument("status", "unrecognized status")
		}
		status = &s
	}

	// A filter naming a tag that does not exist is invalid_argument, not an
	// empty page (spec §6.2): a typo that silently returns nothing is a bad
	// debugging surface.
	filterTags, err := validateTagIDs(ctx, s.store.Q(), msg.GetTagIds())
	if err != nil {
		return nil, err
	}
	tagIDs := make([]uuid.UUID, 0, len(filterTags))
	for _, tag := range filterTags {
		tagIDs = append(tagIDs, tag.ID)
	}

	limit := pageLimit(msg.GetPageSize())
	rows, err := s.store.Q().ListBits(ctx, store.ListBitsParams{
		AfterID:         after,
		Status:          status,
		IncludeArchived: msg.GetIncludeArchived(),
		TagIds:          tagIDs,
		// One more than asked for; trimmed back off below.
		PageLimit: limit + 1,
	})
	if err != nil {
		return nil, toConnectError(err, "listing bits")
	}

	next := ""
	if len(rows) > int(limit) {
		rows = rows[:limit]
		next = encodePageToken(tokenKindBits, rows[len(rows)-1].ID.String())
	}

	// One tag query for the whole page. There is no per-bit tag query anywhere
	// in this package.
	bitIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		bitIDs = append(bitIDs, row.ID)
	}
	tagRows, err := s.store.Q().ListTagsForBits(ctx, bitIDs)
	if err != nil {
		return nil, toConnectError(err, "listing bits")
	}
	tagsByBit := groupTagsByBit(tagRows)

	bits := make([]*setlistv1.Bit, 0, len(rows))
	for _, row := range rows {
		bit, err := bitToProto(row, tagsByBit[row.ID])
		if err != nil {
			return nil, internalError("listing bits", err)
		}
		bits = append(bits, bit)
	}

	return connect.NewResponse(&setlistv1.ListBitsResponse{
		Bits:          bits,
		NextPageToken: next,
	}), nil
}

// UpdateBit updates a bit's metadata and replaces its tag set. Never its body
// — that is CreateBitVersion.
func (s *BitService) UpdateBit(
	ctx context.Context,
	req *connect.Request[setlistv1.UpdateBitRequest],
) (*connect.Response[setlistv1.UpdateBitResponse], error) {
	msg := req.Msg

	bitID, err := parseUUID("bit_id", msg.GetBitId())
	if err != nil {
		return nil, err
	}

	var title *string
	if msg.Title != nil {
		trimmed := strings.TrimSpace(*msg.Title)
		if trimmed == "" {
			return nil, invalidArgument("title", "title must not be blank")
		}
		title = &trimmed
	}

	var status *string
	if msg.Status != nil {
		dbStatus, err := bitStatusToDB(msg.GetStatus())
		if err != nil {
			return nil, invalidArgument("status", "unrecognized status")
		}
		status = &dbStatus
	}

	var (
		bit  store.Bit
		tags []store.Tag
	)
	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		// Locks the row so this orders against a concurrent CreateBitVersion
		// or ArchiveBit rather than interleaving with one.
		if _, err := q.GetBitForUpdate(ctx, bitID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("bit_id", "bit not found")
			}
			return fmt.Errorf("locking bit: %w", err)
		}

		var err error
		tags, err = validateTagIDs(ctx, q, msg.GetTagIds())
		if err != nil {
			return err
		}

		bit, err = q.UpdateBit(ctx, store.UpdateBitParams{
			ID:    bitID,
			Title: title,
			// Presence decides WHETHER the column is written; nullableText
			// decides WHAT. An empty premise string clears it (bit.proto).
			SetPremise:           msg.Premise != nil,
			Premise:              nullableText(msg.Premise),
			EstimatedDurationSec: msg.EstimatedDurationSec,
			Status:               status,
		})
		if err != nil {
			return fmt.Errorf("updating bit: %w", err)
		}

		// Full replace, always: an empty tag_ids list clears every tag
		// (spec §6.2).
		if err := q.DeleteBitTags(ctx, bitID); err != nil {
			return fmt.Errorf("clearing bit tags: %w", err)
		}
		return insertTags(ctx, q, bitID, tags)
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "updating bit")
	}

	proto, err := bitToProto(bit, tagsToProto(tags))
	if err != nil {
		return nil, internalError("updating bit", err)
	}
	return connect.NewResponse(&setlistv1.UpdateBitResponse{Bit: proto}), nil
}

// ArchiveBit stamps archived_at, hiding the bit from the library and the
// builder's picker. Idempotent: a second call keeps the original stamp
// (spec §6.2).
func (s *BitService) ArchiveBit(
	ctx context.Context,
	req *connect.Request[setlistv1.ArchiveBitRequest],
) (*connect.Response[setlistv1.ArchiveBitResponse], error) {
	bitID, err := parseUUID("bit_id", req.Msg.GetBitId())
	if err != nil {
		return nil, err
	}

	now := clock.FromContext(ctx).Now().UTC()

	var (
		bit  store.Bit
		tags []*setlistv1.Tag
	)
	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		if _, err := q.GetBitForUpdate(ctx, bitID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("bit_id", "bit not found")
			}
			return fmt.Errorf("locking bit: %w", err)
		}

		var err error
		bit, err = q.ArchiveBit(ctx, store.ArchiveBitParams{ID: bitID, ArchivedAt: now})
		if err != nil {
			return fmt.Errorf("archiving bit: %w", err)
		}

		tags, err = tagsForBit(ctx, q, bitID)
		return err
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "archiving bit")
	}

	proto, err := bitToProto(bit, tags)
	if err != nil {
		return nil, internalError("archiving bit", err)
	}
	return connect.NewResponse(&setlistv1.ArchiveBitResponse{Bit: proto}), nil
}

// CreateBitVersion records a body change as a new immutable version and points
// current_version_id at it.
func (s *BitService) CreateBitVersion(
	ctx context.Context,
	req *connect.Request[setlistv1.CreateBitVersionRequest],
) (*connect.Response[setlistv1.CreateBitVersionResponse], error) {
	msg := req.Msg

	bitID, err := parseUUID("bit_id", msg.GetBitId())
	if err != nil {
		return nil, err
	}
	versionID, err := newID()
	if err != nil {
		return nil, internalError("creating bit version", err)
	}

	now := clock.FromContext(ctx).Now().UTC()

	var (
		bit     store.Bit
		version store.BitVersion
		tags    []*setlistv1.Tag
	)
	txErr := s.store.InTx(ctx, func(q *store.Queries) error {
		// The row lock is what makes InsertNextBitVersion's
		// coalesce(max(...), 0) + 1 safe: without it two concurrent edits read
		// the same max and one dies on the unique constraint.
		if _, err := q.GetBitForUpdate(ctx, bitID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("bit_id", "bit not found")
			}
			return fmt.Errorf("locking bit: %w", err)
		}

		var err error
		version, err = q.InsertNextBitVersion(ctx, store.InsertNextBitVersionParams{
			ID:        versionID,
			BitID:     bitID,
			Body:      msg.GetBody(),
			Note:      nullableText(msg.Note),
			CreatedAt: now,
		})
		if err != nil {
			return fmt.Errorf("inserting bit version: %w", err)
		}

		bit, err = q.SetBitCurrentVersion(ctx, store.SetBitCurrentVersionParams{
			ID:               bitID,
			CurrentVersionID: &version.ID,
		})
		if err != nil {
			return fmt.Errorf("pointing bit at its new version: %w", err)
		}

		tags, err = tagsForBit(ctx, q, bitID)
		return err
	})
	if txErr != nil {
		return nil, toConnectError(txErr, "creating bit version")
	}

	proto, err := bitToProto(bit, tags)
	if err != nil {
		return nil, internalError("creating bit version", err)
	}
	return connect.NewResponse(&setlistv1.CreateBitVersionResponse{
		BitVersion: bitVersionToProto(version),
		Bit:        proto,
	}), nil
}

// ListBitVersions lists a bit's versions, newest first.
func (s *BitService) ListBitVersions(
	ctx context.Context,
	req *connect.Request[setlistv1.ListBitVersionsRequest],
) (*connect.Response[setlistv1.ListBitVersionsResponse], error) {
	bitID, err := parseUUID("bit_id", req.Msg.GetBitId())
	if err != nil {
		return nil, err
	}

	after, err := decodeVersionCursor(req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}

	// Checked explicitly so an unknown bit is not_found rather than an empty
	// page indistinguishable from a bit with no versions.
	exists, err := s.store.Q().BitExists(ctx, bitID)
	if err != nil {
		return nil, toConnectError(err, "listing bit versions")
	}
	if !exists {
		return nil, notFound("bit_id", "bit not found")
	}

	limit := pageLimit(req.Msg.GetPageSize())
	rows, err := s.store.Q().ListBitVersions(ctx, store.ListBitVersionsParams{
		BitID:              bitID,
		AfterVersionNumber: after,
		PageLimit:          limit + 1,
	})
	if err != nil {
		return nil, toConnectError(err, "listing bit versions")
	}

	next := ""
	if len(rows) > int(limit) {
		rows = rows[:limit]
		next = encodePageToken(tokenKindBitVersions,
			strconv.FormatInt(int64(rows[len(rows)-1].VersionNumber), 10))
	}

	return connect.NewResponse(&setlistv1.ListBitVersionsResponse{
		BitVersions:   bitVersionsToProto(rows),
		NextPageToken: next,
	}), nil
}

// DiffBitVersions returns the server-computed line diff between two versions
// of the same bit. Both directions are legal (spec decision 32), and from ==
// to returns zero hunks — the version picker transits through that pair on
// first paint.
func (s *BitService) DiffBitVersions(
	ctx context.Context,
	req *connect.Request[setlistv1.DiffBitVersionsRequest],
) (*connect.Response[setlistv1.DiffBitVersionsResponse], error) {
	msg := req.Msg

	bitID, err := parseUUID("bit_id", msg.GetBitId())
	if err != nil {
		return nil, err
	}
	fromID, err := parseUUID("from_version_id", msg.GetFromVersionId())
	if err != nil {
		return nil, err
	}
	toID, err := parseUUID("to_version_id", msg.GetToVersionId())
	if err != nil {
		return nil, err
	}

	// bit_id is resolved first so a bogus one reports as not_found on bit_id
	// rather than misleadingly on from_version_id.
	exists, err := s.store.Q().BitExists(ctx, bitID)
	if err != nil {
		return nil, toConnectError(err, "diffing bit versions")
	}
	if !exists {
		return nil, notFound("bit_id", "bit not found")
	}

	ids := []uuid.UUID{fromID}
	if toID != fromID {
		ids = append(ids, toID)
	}
	rows, err := s.store.Q().ListBitVersionsByIDs(ctx, ids)
	if err != nil {
		return nil, toConnectError(err, "diffing bit versions")
	}

	// Indexed by id, never by position: `= ANY` neither orders nor preserves
	// duplicates, and from == to legitimately returns one row.
	byID := make(map[uuid.UUID]store.BitVersion, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}

	from, ok := byID[fromID]
	if !ok {
		return nil, notFound("from_version_id", "bit version not found")
	}
	to, ok := byID[toID]
	if !ok {
		return nil, notFound("to_version_id", "bit version not found")
	}
	if from.BitID != bitID {
		return nil, invalidArgument("from_version_id", "bit version does not belong to bit_id")
	}
	if to.BitID != bitID {
		return nil, invalidArgument("to_version_id", "bit version does not belong to bit_id")
	}

	hunks, err := diffHunks(diff.Lines(from.Body, to.Body))
	if err != nil {
		return nil, internalError("diffing bit versions", err)
	}
	return connect.NewResponse(&setlistv1.DiffBitVersionsResponse{Hunks: hunks}), nil
}

// ListBitPerformances is v1.5 — the raw performance record needs shows, which
// arrive at milestone 5 (spec §5).
func (s *BitService) ListBitPerformances(
	context.Context,
	*connect.Request[setlistv1.ListBitPerformancesRequest],
) (*connect.Response[setlistv1.ListBitPerformancesResponse], error) {
	return nil, unimplementedAtV15("ListBitPerformances")
}

// validateTagIDs returns the tag rows for ids ordered by lower(name), or an
// invalid_argument naming the FIRST missing id in REQUEST order so the error
// is deterministic and assertable.
//
// Resolving explicitly, rather than leaning on the FK's 23503, is the only way
// to produce an indexed field path — and it happens before any write, so an
// unknown tag rolls nothing back.
//
// The length comparison is sound only because protovalidate enforces
// repeated.unique on every tag_ids field. If that is ever relaxed, compare
// sets.
func validateTagIDs(ctx context.Context, q *store.Queries, ids []string) ([]store.Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	parsed := make([]uuid.UUID, 0, len(ids))
	for i, raw := range ids {
		id, err := parseUUID(fmt.Sprintf("tag_ids[%d]", i), raw)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, id)
	}

	rows, err := q.ListTagsByIDs(ctx, parsed)
	if err != nil {
		return nil, fmt.Errorf("loading tags: %w", err)
	}
	if len(rows) == len(parsed) {
		return rows, nil
	}

	found := make(map[uuid.UUID]struct{}, len(rows))
	for _, row := range rows {
		found[row.ID] = struct{}{}
	}
	for i, id := range parsed {
		if _, ok := found[id]; !ok {
			return nil, invalidArgument(fmt.Sprintf("tag_ids[%d]", i), "tag does not exist")
		}
	}
	// len differed but every requested id was found: only possible if the
	// query returned a row nobody asked for.
	return nil, fmt.Errorf("loading tags: got %d rows for %d ids", len(rows), len(parsed))
}

// insertTags writes the already-validated tag set for a bit.
func insertTags(ctx context.Context, q *store.Queries, bitID uuid.UUID, tags []store.Tag) error {
	if len(tags) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(tags))
	for _, tag := range tags {
		ids = append(ids, tag.ID)
	}
	if err := q.InsertBitTags(ctx, store.InsertBitTagsParams{BitID: bitID, TagIds: ids}); err != nil {
		return fmt.Errorf("inserting bit tags: %w", err)
	}
	return nil
}

// tagsForBit loads one bit's tags through the same batch join the list path
// uses, so a bit's tag list is identical however it was loaded (spec §6.6).
func tagsForBit(ctx context.Context, q *store.Queries, bitID uuid.UUID) ([]*setlistv1.Tag, error) {
	rows, err := q.ListTagsForBits(ctx, []uuid.UUID{bitID})
	if err != nil {
		return nil, fmt.Errorf("loading bit tags: %w", err)
	}
	return groupTagsByBit(rows)[bitID], nil
}
