package rpc

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// Constraint names from migrations/0001_schema.sql. A rename there is a
// silent behaviour change here, which is why they are constants and not
// string literals scattered through a switch.
const (
	constraintTagNameLower     = "tags_name_lower_key"
	constraintVersionNumber    = "bit_versions_bit_id_version_number_key"
	constraintBitTagsPK        = "bit_tags_pkey"
	constraintBitTagsTagFK     = "bit_tags_tag_id_fkey"
	constraintBitTagsBitFK     = "bit_tags_bit_id_fkey"
	constraintBitVersionsBitFK = "bit_versions_bit_id_fkey"

	constraintSetlistItemsBit       = "setlist_items_setlist_id_bit_id_key"
	constraintSetlistItemsBitFK     = "setlist_items_bit_id_fkey"
	constraintSetlistItemsSetlistFK = "setlist_items_setlist_id_fkey"
	constraintSetlistTargetDuration = "setlists_target_duration_sec_check"

	constraintShowsVenueFK          = "shows_venue_id_fkey"
	constraintShowsSetlistFK        = "shows_setlist_id_fkey"
	constraintShowsSlotDuration     = "shows_slot_duration_sec_check"
	constraintPerformancesShowBit   = "performances_show_id_bit_id_key"
	constraintPerformancesShowPos   = "performances_show_id_position_key"
	constraintPerformancesBitFK     = "performances_bit_id_fkey"
	constraintPerformancesVersionFK = "performances_bit_version_id_fkey"
	constraintPerformancesShowFK    = "performances_show_id_fkey"
)

// fieldError builds a Connect error carrying a setlist.v1.ErrorDetail naming
// the offending request field (spec §6.1). The description doubles as the
// Connect message, so a JSON client sees the same sentence whether or not it
// decodes details.
func fieldError(code connect.Code, field, description string) *connect.Error {
	err := connect.NewError(code, errors.New(description))
	detail, detailErr := connect.NewErrorDetail(&setlistv1.ErrorDetail{
		Field:       field,
		Description: description,
	})
	if detailErr != nil {
		// A detail that will not marshal must never replace a good error.
		return err
	}
	err.AddDetail(detail)
	return err
}

func invalidArgument(field, description string) *connect.Error {
	return fieldError(connect.CodeInvalidArgument, field, description)
}

func notFound(field, description string) *connect.Error {
	return fieldError(connect.CodeNotFound, field, description)
}

func alreadyExists(field, description string) *connect.Error {
	return fieldError(connect.CodeAlreadyExists, field, description)
}

// failedPrecondition is the optimistic-concurrency answer: the request is
// well-formed and the resource exists, but the client's view of it is stale
// (spec §6.4).
func failedPrecondition(field, description string) *connect.Error {
	return fieldError(connect.CodeFailedPrecondition, field, description)
}

// internalError wraps an unexpected failure. The cause travels with the error
// to the error-logging interceptor, which records it against the request id
// and replaces the message before it reaches the client. Handlers never log —
// an error is handled once.
func internalError(op string, err error) *connect.Error {
	return connect.NewError(connect.CodeInternal, fmt.Errorf("%s: %w", op, err))
}

// storeError classifies a constraint violation the handler's own pre-checks
// did not anticipate — a concurrent writer, plus CreateTag's collision, which
// uses the index on purpose. It returns nil when err is not a constraint
// violation, leaving the caller to report it as internal.
//
// pgx.ErrNoRows is deliberately absent: only the call site knows which field
// path a missing row points at.
func storeError(err error) *connect.Error {
	pgErr := store.PgError(err)
	if pgErr == nil {
		return nil
	}

	switch pgErr.Code {
	case store.PgUniqueViolation:
		switch pgErr.ConstraintName {
		case constraintTagNameLower:
			return alreadyExists("name", "a tag with this name already exists")
		case constraintVersionNumber:
			// Unreachable while CreateBitVersion holds the bit's row lock.
			// Kept as a backstop, and CodeAborted is the honest answer:
			// nothing is wrong with the request, it lost a race.
			return fieldError(connect.CodeAborted, "bit_id",
				"a concurrent edit created a version first; retry")
		case constraintBitTagsPK:
			return invalidArgument("tag_ids", "duplicate tag id")
		case constraintSetlistItemsBit:
			// Unreachable: the proto's CEL rule rejects a duplicate bit_id
			// before the handler runs, and the delete half of the replace has
			// already emptied the collection. Backstop only.
			return invalidArgument("items", "a bit may appear at most once per setlist")
		case constraintPerformancesShowBit, constraintPerformancesShowPos:
			// Both are unreachable while LogShow holds the show's row lock:
			// the entry list is CEL-checked for duplicate bit ids, and
			// positions are assigned from the setlist and an append counter.
			// CodeAborted is the honest answer for a lost race — nothing is
			// wrong with the request.
			return fieldError(connect.CodeAborted, "show_id",
				"a concurrent log wrote this show first; retry")
		}
	case store.PgForeignKeyViolation:
		switch pgErr.ConstraintName {
		case constraintBitTagsTagFK:
			return invalidArgument("tag_ids", "tag does not exist")
		case constraintBitTagsBitFK, constraintBitVersionsBitFK:
			return notFound("bit_id", "bit not found")
		case constraintSetlistItemsBitFK:
			// ReorderSetlist resolves ids itself so it can name the index;
			// this catches a bit deleted between that check and the insert.
			return invalidArgument("items", "bit does not exist")
		case constraintSetlistItemsSetlistFK:
			return notFound("setlist_id", "setlist not found")
		case constraintShowsVenueFK:
			// Not resolved ahead of the insert the way ReorderSetlist resolves
			// bit ids: there is one venue per show, so there is no index to
			// name and the FK is already the exact answer.
			return notFound("venue_id", "venue not found")
		case constraintShowsSetlistFK:
			return notFound("setlist_id", "setlist not found")
		case constraintPerformancesBitFK:
			// LogShow resolves bit ids itself so it can name the entry index;
			// this catches a bit deleted between that check and the insert.
			return invalidArgument("entries", "bit does not exist")
		case constraintPerformancesShowFK:
			return notFound("show_id", "show not found")
		case constraintPerformancesVersionFK:
			// The version is snapshotted server-side, so a dangling one is a
			// bug here, not bad input. Left to internal deliberately.
			return nil
		}
	case store.PgCheckViolation:
		switch pgErr.ConstraintName {
		case constraintSetlistTargetDuration:
			// protovalidate caps this at 21600 already; reachable only if the
			// interceptor is bypassed.
			return invalidArgument("target_duration_sec", "target duration is out of range")
		case constraintShowsSlotDuration:
			return invalidArgument("slot_duration_sec", "slot duration is out of range")
		}
	}

	// bits_current_version_id_fkey, bits_status_check and the 0002 range
	// CHECKs are intentionally unmapped: violating any of them is a bug in
	// this package, and internal is the honest answer.
	return nil
}

// toConnectError passes an already-classified *connect.Error through untouched
// — the transaction closures return those — and classifies everything else.
func toConnectError(err error, op string) error {
	if err == nil {
		return nil
	}
	var connectErr *connect.Error
	if errors.As(err, &connectErr) {
		return connectErr
	}
	if classified := storeError(err); classified != nil {
		return classified
	}
	return internalError(op, err)
}
