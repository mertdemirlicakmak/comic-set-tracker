package rpc

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

// The page token is opaque to clients but it is still a contract: these are
// the properties the three list RPCs depend on, tested without a database
// because none of them need one.

func TestPageToken_RoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		kind   string
		cursor string
	}{
		{name: "uuid cursor", kind: tokenKindBits, cursor: uuid.New().String()},
		{name: "version number", kind: tokenKindBitVersions, cursor: "42"},
		{name: "folded tag name", kind: tokenKindTags, cursor: "aile"},
		// The decoder cuts on the FIRST colon, so a cursor containing one
		// survives intact. Tag names are user text; this WILL happen.
		{name: "cursor containing a colon", kind: tokenKindTags, cursor: "note: to self"},
		{name: "empty cursor", kind: tokenKindTags, cursor: ""},
		{name: "cursor with url-unsafe bytes", kind: tokenKindTags, cursor: "a+b/c=d?e&f"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			token := encodePageToken(tt.kind, tt.cursor)
			got, err := decodePageToken(token, tt.kind)
			if err != nil {
				t.Fatalf("decodePageToken(%q): %v", token, err)
			}
			if got != tt.cursor {
				t.Errorf("cursor = %q, want %q", got, tt.cursor)
			}
		})
	}
}

// TestPageToken_KindIsChecked is the whole reason the kind prefix exists:
// without it a bits cursor (a uuid) would be compared against a folded tag
// name and return a plausible, wrong page instead of an error.
func TestPageToken_KindIsChecked(t *testing.T) {
	t.Parallel()

	bitsToken := encodePageToken(tokenKindBits, uuid.New().String())

	if _, err := decodePageToken(bitsToken, tokenKindTags); err == nil {
		t.Error("a bits token decoded as a tags token, want invalid_argument")
	}
	if _, err := decodeTagsCursor(bitsToken); err == nil {
		t.Error("decodeTagsCursor accepted a bits token")
	}
	if _, err := decodeVersionCursor(bitsToken); err == nil {
		t.Error("decodeVersionCursor accepted a bits token")
	}
}

func TestPageToken_DecodersRejectGarbage(t *testing.T) {
	t.Parallel()

	// Every failure is the same invalid_argument on page_token: the token is
	// opaque, so distinguishing "bad base64" from "wrong list" tells a client
	// nothing it can act on.
	tests := []struct {
		name  string
		token string
	}{
		{name: "not base64url", token: "!!!not base64!!!"},
		{name: "base64 of nonsense", token: encodePageToken("nope/1", "x")},
		{name: "no separator", token: "YmFyZQ"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := decodeBitsCursor(tt.token)
			assertInvalidPageToken(t, err)
		})
	}
}

func TestPageToken_TypedCursors(t *testing.T) {
	t.Parallel()

	t.Run("empty token means the first page", func(t *testing.T) {
		t.Parallel()

		bits, err := decodeBitsCursor("")
		if err != nil || bits != nil {
			t.Errorf("decodeBitsCursor(\"\") = %v, %v; want nil, nil", bits, err)
		}
		versions, err := decodeVersionCursor("")
		if err != nil || versions != nil {
			t.Errorf("decodeVersionCursor(\"\") = %v, %v; want nil, nil", versions, err)
		}
		tags, err := decodeTagsCursor("")
		if err != nil || tags != nil {
			t.Errorf("decodeTagsCursor(\"\") = %v, %v; want nil, nil", tags, err)
		}
	})

	t.Run("bits cursor must be a uuid", func(t *testing.T) {
		t.Parallel()
		_, err := decodeBitsCursor(encodePageToken(tokenKindBits, "not-a-uuid"))
		assertInvalidPageToken(t, err)
	})

	// Version numbers are 1-based (spec §6.6), so anything below 1 is a forged
	// token rather than a legitimate empty page.
	t.Run("version cursor rejects out-of-range numbers", func(t *testing.T) {
		t.Parallel()

		for _, cursor := range []string{"0", "-1", "notanumber", "99999999999999999999"} {
			_, err := decodeVersionCursor(encodePageToken(tokenKindBitVersions, cursor))
			if err == nil {
				t.Errorf("decodeVersionCursor(%q) succeeded, want invalid_argument", cursor)
				continue
			}
			assertInvalidPageToken(t, err)
		}
	})
}

func TestPageLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   int32
		want int32
	}{
		{name: "zero means the AIP-158 default", in: 0, want: defaultPageSize},
		{name: "negative also defaults", in: -1, want: defaultPageSize},
		{name: "in range passes through", in: 7, want: 7},
		{name: "at the cap", in: maxPageSize, want: maxPageSize},
		// protovalidate rejects this before a handler sees it; the clamp is
		// the guarantee that no SQL LIMIT can exceed the cap if that
		// constraint is ever relaxed.
		{name: "over the cap clamps", in: 5000, want: maxPageSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := pageLimit(tt.in); got != tt.want {
				t.Errorf("pageLimit(%d) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func assertInvalidPageToken(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("decode succeeded, want invalid_argument on page_token")
	}
	if got := connect.CodeOf(err); got != connect.CodeInvalidArgument {
		t.Errorf("code = %v, want %v", got, connect.CodeInvalidArgument)
	}
}
