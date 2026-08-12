package server_test

import (
	"testing"
	"time"

	"connectrpc.com/connect"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// createTag is the fixture helper every bit test leans on: tags must exist
// before a bit can reference them (spec §6.2 — the API never conjures tags
// from strings).
func (h *harness) createTag(t *testing.T, name string) *setlistv1.Tag {
	t.Helper()

	resp, err := h.Tags.CreateTag(h.Ctx(t), connect.NewRequest(&setlistv1.CreateTagRequest{
		Name: name,
	}))
	if err != nil {
		t.Fatalf("CreateTag(%q): %v", name, err)
	}
	return resp.Msg.GetTag()
}

func TestCreateTag(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	t.Run("keeps the caller's casing and stamps the injected clock", func(t *testing.T) {
		tag := h.createTag(t, "Aile")
		if tag.GetName() != "Aile" {
			t.Errorf("name = %q, want %q", tag.GetName(), "Aile")
		}
		if got := tag.GetCreatedAt().AsTime(); !got.Equal(h.Now) {
			t.Errorf("created_at = %s, want %s (the x-test-now instant)", got, h.Now)
		}
	})

	t.Run("trims the ends but not the middle", func(t *testing.T) {
		tag := h.createTag(t, "  one  two  ")
		if tag.GetName() != "one  two" {
			t.Errorf("name = %q, want %q — only the ends are trimmed", tag.GetName(), "one  two")
		}
	})

	t.Run("rejects a name that is blank after trimming", func(t *testing.T) {
		// protovalidate's min_len 1 passes "   ", so this is the handler's
		// own check.
		_, err := h.Tags.CreateTag(h.Ctx(t), connect.NewRequest(&setlistv1.CreateTagRequest{
			Name: "   ",
		}))
		wantCode(t, err, connect.CodeInvalidArgument, "name")
	})

	t.Run("rejects an empty name in the schema", func(t *testing.T) {
		// protovalidate answers before the handler, so the detail is a
		// buf.validate.Violations, not a setlist.v1.ErrorDetail.
		_, err := h.Tags.CreateTag(h.Ctx(t), connect.NewRequest(&setlistv1.CreateTagRequest{
			Name: "",
		}))
		wantCode(t, err, connect.CodeInvalidArgument, "")
	})

	t.Run("collides case-folded", func(t *testing.T) {
		h.createTag(t, "Family")

		_, err := h.Tags.CreateTag(h.Ctx(t), connect.NewRequest(&setlistv1.CreateTagRequest{
			Name: "family",
		}))
		wantCode(t, err, connect.CodeAlreadyExists, "name")
	})
}

func TestListTags(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	// Deliberately created out of order and in mixed case: the response order
	// is lower(name) ascending, not insertion order (spec §6.6).
	for _, name := range []string{"Work", "aile", "Crowd", "bar", "Airport", "dogs"} {
		h.createTag(t, name)
	}

	t.Run("orders case-folded by name", func(t *testing.T) {
		resp, err := h.Tags.ListTags(h.Ctx(t), connect.NewRequest(&setlistv1.ListTagsRequest{}))
		if err != nil {
			t.Fatalf("ListTags: %v", err)
		}
		want := []string{"aile", "Airport", "bar", "Crowd", "dogs", "Work"}
		assertTagNames(t, resp.Msg.GetTags(), want)
		if resp.Msg.GetNextPageToken() != "" {
			t.Errorf("next_page_token = %q, want empty — six tags fit one page",
				resp.Msg.GetNextPageToken())
		}
	})

	t.Run("filters by a case-folded prefix", func(t *testing.T) {
		resp, err := h.Tags.ListTags(h.Ctx(t), connect.NewRequest(&setlistv1.ListTagsRequest{
			Query: "AI",
		}))
		if err != nil {
			t.Fatalf("ListTags: %v", err)
		}
		assertTagNames(t, resp.Msg.GetTags(), []string{"aile", "Airport"})
	})

	t.Run("treats a wildcard as a literal", func(t *testing.T) {
		// starts_with, not LIKE: a % typed into the autocomplete box matches
		// nothing rather than everything.
		resp, err := h.Tags.ListTags(h.Ctx(t), connect.NewRequest(&setlistv1.ListTagsRequest{
			Query: "%",
		}))
		if err != nil {
			t.Fatalf("ListTags: %v", err)
		}
		assertTagNames(t, resp.Msg.GetTags(), nil)
	})

	// This is the test that fails if the cursor is lower-cased in Go rather
	// than read from the query's name_folded column.
	t.Run("paginates without repeating or skipping", func(t *testing.T) {
		want := [][]string{
			{"aile", "Airport"},
			{"bar", "Crowd"},
			{"dogs", "Work"},
		}

		token := ""
		for page, wantNames := range want {
			resp, err := h.Tags.ListTags(h.Ctx(t), connect.NewRequest(&setlistv1.ListTagsRequest{
				PageSize:  2,
				PageToken: token,
			}))
			if err != nil {
				t.Fatalf("ListTags page %d: %v", page, err)
			}
			assertTagNames(t, resp.Msg.GetTags(), wantNames)
			token = resp.Msg.GetNextPageToken()

			isLast := page == len(want)-1
			if isLast && token != "" {
				t.Errorf("page %d returned a token, want the walk to end", page)
			}
			if !isLast && token == "" {
				t.Fatalf("page %d returned no token, want more pages", page)
			}
		}
	})

	t.Run("rejects a malformed page token", func(t *testing.T) {
		_, err := h.Tags.ListTags(h.Ctx(t), connect.NewRequest(&setlistv1.ListTagsRequest{
			PageToken: "not-base64url-of-anything!!",
		}))
		wantCode(t, err, connect.CodeInvalidArgument, "page_token")
	})
}

// TestListTags_RejectsAnotherListsToken pins the kind prefix. Without it a
// ListBits cursor — a uuid — would be compared against a folded tag name and
// return a plausible, wrong page.
func TestListTags_RejectsAnotherListsToken(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	for i := range 3 {
		h.createBit(t, bitFixture{Title: "bit " + string(rune('a'+i))})
	}

	bits, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{
		PageSize: 1,
	}))
	if err != nil {
		t.Fatalf("ListBits: %v", err)
	}
	bitsToken := bits.Msg.GetNextPageToken()
	if bitsToken == "" {
		t.Fatal("ListBits returned no token, cannot test cross-list replay")
	}

	_, err = h.Tags.ListTags(h.Ctx(t), connect.NewRequest(&setlistv1.ListTagsRequest{
		PageToken: bitsToken,
	}))
	wantCode(t, err, connect.CodeInvalidArgument, "page_token")
}

// TestTagService_V15Unimplemented pins the deliberate scope boundary: these
// three exist in the v1 schema but their screen is v1.5 (spec §7.1).
func TestTagService_V15Unimplemented(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	tag := h.createTag(t, "family")
	other := h.createTag(t, "work")

	tests := []struct {
		name string
		call func() error
	}{
		{"RenameTag", func() error {
			_, err := h.Tags.RenameTag(h.Ctx(t), connect.NewRequest(&setlistv1.RenameTagRequest{
				TagId: tag.GetId(), Name: "kin",
			}))
			return err
		}},
		{"MergeTags", func() error {
			_, err := h.Tags.MergeTags(h.Ctx(t), connect.NewRequest(&setlistv1.MergeTagsRequest{
				SourceTagId: tag.GetId(), TargetTagId: other.GetId(),
			}))
			return err
		}},
		{"DeleteTag", func() error {
			_, err := h.Tags.DeleteTag(h.Ctx(t), connect.NewRequest(&setlistv1.DeleteTagRequest{
				TagId: tag.GetId(),
			}))
			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantCode(t, tt.call(), connect.CodeUnimplemented, "")
		})
	}
}

// TestCreateTag_ClockIsPerRequest proves the x-test-now header is honoured per
// call rather than latched once at startup.
func TestCreateTag_ClockIsPerRequest(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	later := h.Now.Add(72 * time.Hour)

	resp, err := h.Tags.CreateTag(h.At(t, later), connect.NewRequest(&setlistv1.CreateTagRequest{
		Name: "late",
	}))
	if err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	if got := resp.Msg.GetTag().GetCreatedAt().AsTime(); !got.Equal(later) {
		t.Errorf("created_at = %s, want %s", got, later)
	}
}

func assertTagNames(t *testing.T, tags []*setlistv1.Tag, want []string) {
	t.Helper()

	got := make([]string, 0, len(tags))
	for _, tag := range tags {
		got = append(got, tag.GetName())
	}
	if len(got) != len(want) {
		t.Fatalf("tags = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("tags = %v, want %v", got, want)
		}
	}
}
