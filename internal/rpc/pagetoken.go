package rpc

import (
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

const (
	// AIP-158's default and cap (spec §6.1). page_size 0 means the default.
	defaultPageSize = 50
	maxPageSize     = 200
)

// Cursor kinds. The trailing /1 versions the scheme: a compound cursor later
// bumps to /2 and old tokens fail the kind check instead of being misread.
const (
	tokenKindBits        = "bits/1"
	tokenKindBitVersions = "bit_versions/1"
	tokenKindTags        = "tags/1"
	tokenKindSetlists    = "setlists/1"
)

// encodePageToken renders "<kind>:<cursor>" as unpadded base64url.
//
// The kind prefix is what stops a ListBits token being replayed against
// ListTags: those cursors are a uuid and a folded tag name, and comparing one
// against the other would return a plausible, wrong page instead of an error.
func encodePageToken(kind, cursor string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(kind + ":" + cursor))
}

// decodePageToken reverses encodePageToken and checks the kind. It cuts on the
// FIRST colon, so a cursor containing one — a tag named "note: to self" —
// round-trips intact.
//
// Every failure is the same invalid_argument on page_token: the token is
// opaque, so telling the client "bad base64" rather than "wrong list" gives it
// nothing it can act on.
func decodePageToken(token, wantKind string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", invalidArgument("page_token", "malformed page token")
	}
	kind, cursor, found := strings.Cut(string(raw), ":")
	if !found || kind != wantKind {
		return "", invalidArgument("page_token", "malformed page token")
	}
	return cursor, nil
}

// decodeBitsCursor returns nil for "first page". The cursor's TYPE is part of
// the token contract, so it is validated here rather than blowing up as a 500
// downstream.
func decodeBitsCursor(token string) (*uuid.UUID, error) {
	if token == "" {
		return nil, nil
	}
	cursor, err := decodePageToken(token, tokenKindBits)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(cursor)
	if err != nil {
		return nil, invalidArgument("page_token", "malformed page token")
	}
	return &id, nil
}

// decodeSetlistsCursor returns nil for "first page". Same keyset shape as
// bits — a UUIDv7 id — but a distinct kind, so a bits token replayed here
// fails the check instead of returning a plausible, wrong page.
func decodeSetlistsCursor(token string) (*uuid.UUID, error) {
	if token == "" {
		return nil, nil
	}
	cursor, err := decodePageToken(token, tokenKindSetlists)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(cursor)
	if err != nil {
		return nil, invalidArgument("page_token", "malformed page token")
	}
	return &id, nil
}

// decodeVersionCursor returns nil for "first page". Version numbers are
// 1-based, so anything below 1 is a forged token, not an empty page.
func decodeVersionCursor(token string) (*int32, error) {
	if token == "" {
		return nil, nil
	}
	cursor, err := decodePageToken(token, tokenKindBitVersions)
	if err != nil {
		return nil, err
	}
	n, err := strconv.ParseInt(cursor, 10, 32)
	if err != nil || n < 1 {
		return nil, invalidArgument("page_token", "malformed page token")
	}
	n32 := int32(n)
	return &n32, nil
}

// decodeTagsCursor returns nil for "first page". The cursor is a folded tag
// name produced by Postgres' lower(), never by Go's strings.ToLower.
func decodeTagsCursor(token string) (*string, error) {
	if token == "" {
		return nil, nil
	}
	cursor, err := decodePageToken(token, tokenKindTags)
	if err != nil {
		return nil, err
	}
	return &cursor, nil
}

// pageLimit applies AIP-158's default and cap. protovalidate already rejects
// page_size > 200, so the cap branch is unreachable today; it stays as the
// guarantee that no SQL LIMIT can exceed 200 if that constraint is relaxed.
//
// The +1 that decides next_page_token is NOT folded in here: it belongs at the
// call site, next to the slice that trims it back off, where it is visible.
func pageLimit(pageSize int32) int32 {
	switch {
	case pageSize <= 0:
		return defaultPageSize
	case pageSize > maxPageSize:
		return maxPageSize
	default:
		return pageSize
	}
}
