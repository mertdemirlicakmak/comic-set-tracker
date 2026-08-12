package rpc

import (
	"context"
	"errors"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// VenueService implements setlist.v1.VenueService — minimal CRUD (spec §5).
// There is no DeleteVenue: shows reference venues ON DELETE RESTRICT and a
// show is the durable record, so a venue that has ever hosted one cannot go.
//
// Like the other services it does NOT embed the Unimplemented handler:
// embedding means a typo compiles and silently serves Unimplemented forever.
type VenueService struct {
	store *store.Store
}

// NewVenueService builds the service over an open store.
func NewVenueService(st *store.Store) *VenueService { return &VenueService{store: st} }

var _ setlistv1connect.VenueServiceHandler = (*VenueService)(nil)

func (s *VenueService) CreateVenue(
	ctx context.Context,
	req *connect.Request[setlistv1.CreateVenueRequest],
) (*connect.Response[setlistv1.CreateVenueResponse], error) {
	msg := req.Msg

	// protovalidate's min_len 1 passes "   ", and an all-whitespace name would
	// come back out violating the same rule on the response.
	name := strings.TrimSpace(msg.GetName())
	if name == "" {
		return nil, invalidArgument("name", "name must not be blank")
	}
	city := strings.TrimSpace(msg.GetCity())
	if city == "" {
		return nil, invalidArgument("city", "city must not be blank")
	}

	roomType, err := roomTypeToDB(msg.GetRoomType())
	if err != nil {
		return nil, invalidArgument("room_type", "must be a known room type")
	}

	id, err := newID()
	if err != nil {
		return nil, internalError("creating venue", err)
	}

	row, err := s.store.Q().CreateVenue(ctx, store.CreateVenueParams{
		ID:       id,
		Name:     name,
		City:     city,
		RoomType: roomType,
		Notes:    nullableText(msg.Notes),
	})
	if err != nil {
		return nil, toConnectError(err, "creating venue")
	}

	venue, err := venueToProto(row)
	if err != nil {
		return nil, internalError("creating venue", err)
	}
	return connect.NewResponse(&setlistv1.CreateVenueResponse{Venue: venue}), nil
}

// ListVenues lists venues alphabetically by folded name — a venue list is read
// alphabetically, and insertion order tells nobody anything.
func (s *VenueService) ListVenues(
	ctx context.Context,
	req *connect.Request[setlistv1.ListVenuesRequest],
) (*connect.Response[setlistv1.ListVenuesResponse], error) {
	msg := req.Msg

	after, err := decodeVenuesCursor(msg.GetPageToken())
	if err != nil {
		return nil, err
	}

	limit := pageLimit(msg.GetPageSize())
	params := store.ListVenuesParams{PageLimit: limit + 1}
	if after != nil {
		params.AfterNameFolded = &after.Name
		params.AfterID = &after.ID
	}

	rows, err := s.store.Q().ListVenues(ctx, params)
	if err != nil {
		return nil, toConnectError(err, "listing venues")
	}

	next := ""
	if len(rows) > int(limit) {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		// row.NameFolded, never strings.ToLower(row.Name): Postgres lower()
		// and Go's are different functions, and a Go-computed cursor is not
		// guaranteed to sit in this ORDER BY's key space. Turkish İ is exactly
		// where they part company.
		next = encodeVenuesCursor(last.NameFolded, last.ID)
	}

	venues, err := listVenueRowsToProto(rows)
	if err != nil {
		return nil, internalError("listing venues", err)
	}
	return connect.NewResponse(&setlistv1.ListVenuesResponse{
		Venues:        venues,
		NextPageToken: next,
	}), nil
}

func (s *VenueService) UpdateVenue(
	ctx context.Context,
	req *connect.Request[setlistv1.UpdateVenueRequest],
) (*connect.Response[setlistv1.UpdateVenueResponse], error) {
	msg := req.Msg

	venueID, err := parseUUID("venue_id", msg.GetVenueId())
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

	var city *string
	if msg.City != nil {
		trimmed := strings.TrimSpace(*msg.City)
		if trimmed == "" {
			return nil, invalidArgument("city", "city must not be blank")
		}
		city = &trimmed
	}

	var roomType *string
	if msg.RoomType != nil {
		value, err := roomTypeToDB(msg.GetRoomType())
		if err != nil {
			return nil, invalidArgument("room_type", "must be a known room type")
		}
		roomType = &value
	}

	row, err := s.store.Q().UpdateVenue(ctx, store.UpdateVenueParams{
		ID:       venueID,
		Name:     name,
		City:     city,
		RoomType: roomType,
		// An empty string clears the notes (venue.proto), so presence and
		// value are two separate parameters: SetNotes says whether to touch
		// the column at all, Notes says what to put there.
		SetNotes: msg.Notes != nil,
		Notes:    nullableText(msg.Notes),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFound("venue_id", "venue not found")
		}
		return nil, toConnectError(err, "updating venue")
	}

	venue, err := venueToProto(row)
	if err != nil {
		return nil, internalError("updating venue", err)
	}
	return connect.NewResponse(&setlistv1.UpdateVenueResponse{Venue: venue}), nil
}
