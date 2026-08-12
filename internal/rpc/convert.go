package rpc

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/diff"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// nullableText is the write-side half of the optional-text mapping: an empty
// or whitespace-only value becomes SQL NULL, and what is kept is trimmed.
// Without it CreateBit would store an empty string for an empty premise while UpdateBit
// stored NULL for the same input — two representations of "no premise", one of
// which round-trips as a present-but-empty optional string (spec §6.6).
//
// PRESENCE IS RESOLVED BY THE CALLER, before this runs: pass nil for absent.
// Collapsing absent and empty here would destroy `optional`'s reason for
// existing and silently clear the premise on every UpdateBit that omits it.
func nullableText(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func bitStatusToProto(s string) (setlistv1.BitStatus, error) {
	switch s {
	case statusDraft:
		return setlistv1.BitStatus_BIT_STATUS_DRAFT, nil
	case statusActive:
		return setlistv1.BitStatus_BIT_STATUS_ACTIVE, nil
	case statusRetired:
		return setlistv1.BitStatus_BIT_STATUS_RETIRED, nil
	default:
		return setlistv1.BitStatus_BIT_STATUS_UNSPECIFIED,
			fmt.Errorf("unrecognized bit status %q", s)
	}
}

// bitStatusToDB maps the wire enum onto the status column. UNSPECIFIED is an
// error: callers resolve "no filter" and "leave unchanged" before calling.
func bitStatusToDB(s setlistv1.BitStatus) (string, error) {
	switch s {
	case setlistv1.BitStatus_BIT_STATUS_DRAFT:
		return statusDraft, nil
	case setlistv1.BitStatus_BIT_STATUS_ACTIVE:
		return statusActive, nil
	case setlistv1.BitStatus_BIT_STATUS_RETIRED:
		return statusRetired, nil
	default:
		return "", fmt.Errorf("unrecognized bit status %v", s)
	}
}

// bitToProto returns an error rather than a half-filled Bit: an unrecognized
// status and a bit with no current version are both broken invariants that
// must surface as internal, not as a blank field on a 200 response.
func bitToProto(row store.Bit, tags []*setlistv1.Tag) (*setlistv1.Bit, error) {
	status, err := bitStatusToProto(row.Status)
	if err != nil {
		return nil, err
	}
	// Nullable only because bits <-> bit_versions is a circular FK and the
	// pointer is set in the same transaction that inserts version 1. A
	// committed bit without one is corruption, not a state to render.
	if row.CurrentVersionID == nil {
		return nil, fmt.Errorf("bit %s has no current version", row.ID)
	}
	if tags == nil {
		tags = []*setlistv1.Tag{}
	}

	return &setlistv1.Bit{
		Id:                   row.ID.String(),
		Title:                row.Title,
		Premise:              row.Premise,
		EstimatedDurationSec: row.EstimatedDurationSec,
		Status:               status,
		CurrentVersionId:     row.CurrentVersionID.String(),
		Tags:                 tags,
		CreatedAt:            timestamppb.New(row.CreatedAt),
		ArchivedAt:           timestampOrNil(row.ArchivedAt),
	}, nil
}

func bitVersionToProto(row store.BitVersion) *setlistv1.BitVersion {
	return &setlistv1.BitVersion{
		Id:            row.ID.String(),
		BitId:         row.BitID.String(),
		VersionNumber: row.VersionNumber,
		Body:          row.Body,
		Note:          row.Note,
		CreatedAt:     timestamppb.New(row.CreatedAt),
	}
}

func bitVersionsToProto(rows []store.BitVersion) []*setlistv1.BitVersion {
	out := make([]*setlistv1.BitVersion, 0, len(rows))
	for _, row := range rows {
		out = append(out, bitVersionToProto(row))
	}
	return out
}

func tagToProto(row store.Tag) *setlistv1.Tag {
	return &setlistv1.Tag{
		Id:        row.ID.String(),
		Name:      row.Name,
		CreatedAt: timestamppb.New(row.CreatedAt),
	}
}

func tagsToProto(rows []store.Tag) []*setlistv1.Tag {
	out := make([]*setlistv1.Tag, 0, len(rows))
	for _, row := range rows {
		out = append(out, tagToProto(row))
	}
	return out
}

// listTagRowToProto exists because ListTags projects an extra name_folded
// column, which makes sqlc emit a row type distinct from store.Tag.
func listTagRowToProto(row store.ListTagsRow) *setlistv1.Tag {
	return &setlistv1.Tag{
		Id:        row.ID.String(),
		Name:      row.Name,
		CreatedAt: timestamppb.New(row.CreatedAt),
	}
}

// groupTagsByBit collapses the flat ListTagsForBits projection into per-bit
// proto slices, preserving the query's lower(name) ordering. This is the whole
// of ListBits' N+1 avoidance; there is no per-bit tag query anywhere.
func groupTagsByBit(rows []store.ListTagsForBitsRow) map[uuid.UUID][]*setlistv1.Tag {
	byBit := make(map[uuid.UUID][]*setlistv1.Tag)
	for _, row := range rows {
		byBit[row.BitID] = append(byBit[row.BitID], tagToProto(row.Tag))
	}
	return byBit
}

// setlistToProto assembles a Setlist and computes estimated_duration_sec as
// the sum of its member bits' estimates (spec §4.3). The sum is derived here,
// from the items already loaded, rather than by a SUM() query: it is the same
// number either way, and one source means the wire total can never disagree
// with the rows printed under it.
//
// Archived bits are included in the sum on purpose — one on a setlist still
// counts toward its duration, and dropping it would silently shorten a saved
// set (spec §4.1).
//
// int32 cannot overflow here: 200 items (the proto's repeated cap) at 7200
// seconds each (the bit cap) is 1,440,000.
func setlistToProto(row store.Setlist, items []*setlistv1.SetlistItem) *setlistv1.Setlist {
	if items == nil {
		items = []*setlistv1.SetlistItem{}
	}
	var total int32
	for _, item := range items {
		total += item.GetBit().GetEstimatedDurationSec()
	}

	return &setlistv1.Setlist{
		Id:                   row.ID.String(),
		Name:                 row.Name,
		TargetDurationSec:    row.TargetDurationSec,
		Version:              row.Version,
		IsTemplate:           row.IsTemplate,
		Items:                items,
		EstimatedDurationSec: total,
		CreatedAt:            timestamppb.New(row.CreatedAt),
	}
}

// groupSetlistItems collapses the flat ListSetlistItemsForSetlists projection
// into per-setlist proto slices, preserving the query's position ordering.
// This is the whole of ListSetlists' N+1 avoidance; there is no per-setlist
// item query anywhere.
func groupSetlistItems(
	rows []store.ListSetlistItemsForSetlistsRow,
	tagsByBit map[uuid.UUID][]*setlistv1.Tag,
) (map[uuid.UUID][]*setlistv1.SetlistItem, error) {
	bySetlist := make(map[uuid.UUID][]*setlistv1.SetlistItem)
	for _, row := range rows {
		bit, err := bitToProto(row.Bit, tagsByBit[row.Bit.ID])
		if err != nil {
			return nil, err
		}
		bySetlist[row.SetlistItem.SetlistID] = append(
			bySetlist[row.SetlistItem.SetlistID],
			&setlistv1.SetlistItem{
				Id:        row.SetlistItem.ID.String(),
				SetlistId: row.SetlistItem.SetlistID.String(),
				BitId:     row.SetlistItem.BitID.String(),
				Position:  row.SetlistItem.Position,
				Note:      row.SetlistItem.Note,
				Bit:       bit,
			},
		)
	}
	return bySetlist, nil
}

func timestampOrNil(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

// diffHunks maps internal/diff's output onto the wire messages. It does NOT
// clamp: start lines are >= 1 by construction, and clamping would ship a wrong
// line number inside a schema-valid response. A start below 1 is a bug in
// internal/diff and is reported as internal.
func diffHunks(hunks []diff.Hunk) ([]*setlistv1.DiffHunk, error) {
	out := make([]*setlistv1.DiffHunk, 0, len(hunks))
	for i, hunk := range hunks {
		if hunk.FromStart < 1 || hunk.ToStart < 1 {
			return nil, fmt.Errorf("hunk %d has start lines (%d, %d); both must be >= 1",
				i, hunk.FromStart, hunk.ToStart)
		}
		lines := make([]*setlistv1.DiffLine, 0, len(hunk.Lines))
		for j, line := range hunk.Lines {
			lineType, err := diffLineType(line.Type)
			if err != nil {
				return nil, fmt.Errorf("hunk %d line %d: %w", i, j, err)
			}
			lines = append(lines, &setlistv1.DiffLine{Type: lineType, Text: line.Text})
		}
		out = append(out, &setlistv1.DiffHunk{
			FromStartLine: int32(hunk.FromStart),
			ToStartLine:   int32(hunk.ToStart),
			Lines:         lines,
		})
	}
	return out, nil
}

func diffLineType(t diff.LineType) (setlistv1.DiffLineType, error) {
	switch t {
	case diff.LineContext:
		return setlistv1.DiffLineType_DIFF_LINE_TYPE_CONTEXT, nil
	case diff.LineAdded:
		return setlistv1.DiffLineType_DIFF_LINE_TYPE_ADDED, nil
	case diff.LineRemoved:
		return setlistv1.DiffLineType_DIFF_LINE_TYPE_REMOVED, nil
	default:
		return setlistv1.DiffLineType_DIFF_LINE_TYPE_UNSPECIFIED,
			fmt.Errorf("unrecognized diff line type %d", t)
	}
}
