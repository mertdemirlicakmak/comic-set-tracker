package rpc

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/clock"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// TagService implements setlist.v1.TagService.
//
// It does NOT embed UnimplementedTagServiceHandler: embedding means a typo
// (Listtags) compiles and silently serves Unimplemented forever. The three
// v1.5 RPCs are written out below instead.
type TagService struct {
	store *store.Store
}

// NewTagService builds the service over an open store.
func NewTagService(st *store.Store) *TagService { return &TagService{store: st} }

var _ setlistv1connect.TagServiceHandler = (*TagService)(nil)

// CreateTag creates a tag. Names are unique case-folded.
func (s *TagService) CreateTag(
	ctx context.Context,
	req *connect.Request[setlistv1.CreateTagRequest],
) (*connect.Response[setlistv1.CreateTagResponse], error) {
	// protovalidate's min_len 1 passes "   ". Only the ends are trimmed:
	// "one  two" and "one two" stay distinct tags.
	name := strings.TrimSpace(req.Msg.GetName())
	if name == "" {
		return nil, invalidArgument("name", "name must not be blank")
	}

	id, err := newID()
	if err != nil {
		return nil, internalError("creating tag", err)
	}

	tag, err := s.store.Q().CreateTag(ctx, store.CreateTagParams{
		ID:        id,
		Name:      name,
		CreatedAt: clock.FromContext(ctx).Now().UTC(),
	})
	if err != nil {
		// ON CONFLICT (lower(name)) DO NOTHING returns zero rows rather than a
		// 23505, so the collision arrives here as ErrNoRows. CreateTagResponse
		// has nowhere to carry the existing tag's id — the client re-queries.
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, alreadyExists("name", "a tag with this name already exists")
		}
		return nil, toConnectError(err, "creating tag")
	}

	return connect.NewResponse(&setlistv1.CreateTagResponse{Tag: tagToProto(tag)}), nil
}

// ListTags lists tags case-folded by name, optionally filtered by a name
// prefix for autocomplete.
func (s *TagService) ListTags(
	ctx context.Context,
	req *connect.Request[setlistv1.ListTagsRequest],
) (*connect.Response[setlistv1.ListTagsResponse], error) {
	after, err := decodeTagsCursor(req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}

	limit := pageLimit(req.Msg.GetPageSize())
	rows, err := s.store.Q().ListTags(ctx, store.ListTagsParams{
		Query:           req.Msg.GetQuery(),
		AfterNameFolded: after,
		// One more than asked for: the extra row decides next_page_token with
		// no COUNT and no trailing empty page.
		PageLimit: limit + 1,
	})
	if err != nil {
		return nil, toConnectError(err, "listing tags")
	}

	next := ""
	if len(rows) > int(limit) {
		rows = rows[:limit]
		// The cursor is the DATABASE's lower(name), never Go's
		// strings.ToLower: they are different functions, and a Go-computed
		// cursor is not guaranteed to live in this ORDER BY's key space.
		next = encodePageToken(tokenKindTags, rows[len(rows)-1].NameFolded)
	}

	tags := make([]*setlistv1.Tag, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, listTagRowToProto(row))
	}

	return connect.NewResponse(&setlistv1.ListTagsResponse{
		Tags:          tags,
		NextPageToken: next,
	}), nil
}

// RenameTag is v1.5 — the tag management screen it serves is v1.5 (spec §7.1).
func (s *TagService) RenameTag(
	context.Context,
	*connect.Request[setlistv1.RenameTagRequest],
) (*connect.Response[setlistv1.RenameTagResponse], error) {
	return nil, unimplementedAtV15("RenameTag")
}

// MergeTags is v1.5 — see RenameTag.
func (s *TagService) MergeTags(
	context.Context,
	*connect.Request[setlistv1.MergeTagsRequest],
) (*connect.Response[setlistv1.MergeTagsResponse], error) {
	return nil, unimplementedAtV15("MergeTags")
}

// DeleteTag is v1.5 — see RenameTag.
func (s *TagService) DeleteTag(
	context.Context,
	*connect.Request[setlistv1.DeleteTagRequest],
) (*connect.Response[setlistv1.DeleteTagResponse], error) {
	return nil, unimplementedAtV15("DeleteTag")
}

// unimplementedAtV15 is the answer for RPCs that exist in the v1 schema but
// whose screen is v1.5 (spec §5). The message names the milestone so a caller
// hitting one knows it is scheduled, not broken.
func unimplementedAtV15(rpc string) error {
	return connect.NewError(connect.CodeUnimplemented,
		fmt.Errorf("%s arrives at v1.5", rpc))
}
