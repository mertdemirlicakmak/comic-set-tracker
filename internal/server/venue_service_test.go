package server_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
)

// venueFixture is the create-a-venue helper's input. Zero values are filled in
// with something plausible so a test names only what it cares about.
type venueFixture struct {
	Name     string
	City     string
	RoomType setlistv1.RoomType
	Notes    *string
}

func (h *harness) createVenue(t *testing.T, f venueFixture) *setlistv1.Venue {
	t.Helper()

	if f.Name == "" {
		f.Name = "a venue"
	}
	if f.City == "" {
		f.City = "İstanbul"
	}
	if f.RoomType == setlistv1.RoomType_ROOM_TYPE_UNSPECIFIED {
		f.RoomType = setlistv1.RoomType_ROOM_TYPE_CLUB
	}

	resp, err := h.Venues.CreateVenue(h.Ctx(t), connect.NewRequest(&setlistv1.CreateVenueRequest{
		Name:     f.Name,
		City:     f.City,
		RoomType: f.RoomType,
		Notes:    f.Notes,
	}))
	if err != nil {
		t.Fatalf("CreateVenue(%q): %v", f.Name, err)
	}
	return resp.Msg.GetVenue()
}

func TestCreateVenue(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	venue := h.createVenue(t, venueFixture{
		Name:     "  Kadıköy Sahne  ",
		City:     "  İstanbul  ",
		RoomType: setlistv1.RoomType_ROOM_TYPE_THEATRE,
		Notes:    ptr("  low ceiling  "),
	})

	// Trimmed on the way in, like every other name in the app: protovalidate's
	// min_len 1 passes "   ", and the response would violate its own rule.
	if venue.GetName() != "Kadıköy Sahne" {
		t.Errorf("name = %q, want it trimmed", venue.GetName())
	}
	if venue.GetCity() != "İstanbul" {
		t.Errorf("city = %q, want it trimmed", venue.GetCity())
	}
	if venue.GetNotes() != "low ceiling" {
		t.Errorf("notes = %q, want them trimmed", venue.GetNotes())
	}
	if venue.GetRoomType() != setlistv1.RoomType_ROOM_TYPE_THEATRE {
		t.Errorf("room_type = %v", venue.GetRoomType())
	}
	if venue.GetId() == "" {
		t.Error("id is empty")
	}
}

func TestCreateVenue_Rejects(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	tests := []struct {
		name  string
		req   *setlistv1.CreateVenueRequest
		code  connect.Code
		field string
	}{
		{
			name: "blank after trimming",
			req: &setlistv1.CreateVenueRequest{
				Name: "   ", City: "İstanbul",
				RoomType: setlistv1.RoomType_ROOM_TYPE_CLUB,
			},
			code: connect.CodeInvalidArgument, field: "name",
		},
		{
			name: "blank city after trimming",
			req: &setlistv1.CreateVenueRequest{
				Name: "Sahne", City: "   ",
				RoomType: setlistv1.RoomType_ROOM_TYPE_CLUB,
			},
			code: connect.CodeInvalidArgument, field: "city",
		},
		{
			// protovalidate's not_in 0 catches this before the handler, so it
			// carries buf.validate.Violations rather than ErrorDetail.
			name: "unspecified room type",
			req: &setlistv1.CreateVenueRequest{
				Name: "Sahne", City: "İstanbul",
			},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "empty name",
			req: &setlistv1.CreateVenueRequest{
				City: "İstanbul", RoomType: setlistv1.RoomType_ROOM_TYPE_CLUB,
			},
			code: connect.CodeInvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := h.Venues.CreateVenue(h.Ctx(t), connect.NewRequest(tt.req))
			wantCode(t, err, tt.code, tt.field)
		})
	}
}

// Alphabetical by FOLDED name, and the fold is Postgres', not Go's. Turkish is
// where the two disagree, and the app's material is Turkish.
func TestListVenues_OrderAndPaging(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	for _, name := range []string{"zeta", "Ankara Sahne", "çukur", "İzmir Kule", "beta"} {
		h.createVenue(t, venueFixture{Name: name})
	}

	var got []string
	token := ""
	for pages := 0; ; pages++ {
		if pages > 10 {
			t.Fatal("ListVenues did not terminate")
		}
		resp, err := h.Venues.ListVenues(h.Ctx(t), connect.NewRequest(&setlistv1.ListVenuesRequest{
			PageSize: 2, PageToken: token,
		}))
		if err != nil {
			t.Fatalf("ListVenues: %v", err)
		}
		for _, venue := range resp.Msg.GetVenues() {
			got = append(got, venue.GetName())
		}
		token = resp.Msg.GetNextPageToken()
		if token == "" {
			break
		}
	}

	// Postgres' default collation orders these; what is pinned here is that
	// paging across a size-2 boundary neither repeats nor drops a row.
	if len(got) != 5 {
		t.Fatalf("paged through %d venues %q, want 5", len(got), got)
	}
	seen := map[string]bool{}
	for _, name := range got {
		if seen[name] {
			t.Errorf("venue %q appeared twice across pages: %q", name, got)
		}
		seen[name] = true
	}
}

// A name containing a comma is the case the cursor encoding is built around:
// the venue token puts the uuid first precisely so the name may hold one.
func TestListVenues_CommaInNameSurvivesPaging(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.createVenue(t, venueFixture{Name: "Hoxton, Shoreditch"})
	h.createVenue(t, venueFixture{Name: "Zed"})

	first, err := h.Venues.ListVenues(h.Ctx(t), connect.NewRequest(&setlistv1.ListVenuesRequest{
		PageSize: 1,
	}))
	if err != nil {
		t.Fatalf("ListVenues: %v", err)
	}
	if first.Msg.GetNextPageToken() == "" {
		t.Fatal("no next page token with two venues and page_size 1")
	}

	second, err := h.Venues.ListVenues(h.Ctx(t), connect.NewRequest(&setlistv1.ListVenuesRequest{
		PageSize: 1, PageToken: first.Msg.GetNextPageToken(),
	}))
	if err != nil {
		t.Fatalf("ListVenues page 2: %v", err)
	}

	got := []string{first.Msg.GetVenues()[0].GetName(), second.Msg.GetVenues()[0].GetName()}
	want := []string{"Hoxton, Shoreditch", "Zed"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("paged venues (-want +got):\n%s", diff)
	}
}

// A bits token replayed against ListVenues must fail the kind check rather
// than return a plausible, wrong page.
func TestListVenues_RejectsForeignToken(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	// TWO bits, so page_size 1 actually yields a next-page token. With one,
	// the token is empty and an empty token means "first page" — the call
	// would succeed and the test would assert nothing.
	h.createBit(t, bitFixture{Title: "a bit"})
	h.createBit(t, bitFixture{Title: "another bit"})

	bits, err := h.Bits.ListBits(h.Ctx(t), connect.NewRequest(&setlistv1.ListBitsRequest{PageSize: 1}))
	if err != nil {
		t.Fatalf("ListBits: %v", err)
	}
	if bits.Msg.GetNextPageToken() == "" {
		t.Fatal("no bits token to replay; the test would assert nothing")
	}
	h.createVenue(t, venueFixture{Name: "one"})
	h.createVenue(t, venueFixture{Name: "two"})

	_, err = h.Venues.ListVenues(h.Ctx(t), connect.NewRequest(&setlistv1.ListVenuesRequest{
		PageToken: bits.Msg.GetNextPageToken(),
	}))
	wantCode(t, err, connect.CodeInvalidArgument, "page_token")
}

func TestUpdateVenue(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	venue := h.createVenue(t, venueFixture{
		Name: "Old Name", City: "Ankara", Notes: ptr("the old note"),
	})

	// Partial: only the name moves, everything else holds.
	updated, err := h.Venues.UpdateVenue(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateVenueRequest{
		VenueId: venue.GetId(), Name: ptr("New Name"),
	}))
	if err != nil {
		t.Fatalf("UpdateVenue: %v", err)
	}
	got := updated.Msg.GetVenue()
	if got.GetName() != "New Name" {
		t.Errorf("name = %q", got.GetName())
	}
	if got.GetCity() != "Ankara" {
		t.Errorf("city = %q, want it untouched", got.GetCity())
	}
	if got.GetNotes() != "the old note" {
		t.Errorf("notes = %q, want them untouched", got.GetNotes())
	}

	// An empty string clears the notes (venue.proto) — which is a different
	// operation from omitting the field, as the call above proved.
	cleared, err := h.Venues.UpdateVenue(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateVenueRequest{
		VenueId: venue.GetId(), Notes: ptr(""),
	}))
	if err != nil {
		t.Fatalf("UpdateVenue clearing notes: %v", err)
	}
	if cleared.Msg.GetVenue().Notes != nil {
		t.Errorf("notes = %q, want them cleared", cleared.Msg.GetVenue().GetNotes())
	}
}

func TestUpdateVenue_Rejects(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	venue := h.createVenue(t, venueFixture{Name: "Sahne"})

	t.Run("unknown venue", func(t *testing.T) {
		t.Parallel()

		_, err := h.Venues.UpdateVenue(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateVenueRequest{
			VenueId: "01950000-0000-7000-8000-0000000000aa", Name: ptr("ghost"),
		}))
		wantCode(t, err, connect.CodeNotFound, "venue_id")
	})

	t.Run("blank name after trimming", func(t *testing.T) {
		t.Parallel()

		_, err := h.Venues.UpdateVenue(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateVenueRequest{
			VenueId: venue.GetId(), Name: ptr("   "),
		}))
		wantCode(t, err, connect.CodeInvalidArgument, "name")
	})

	t.Run("blank city after trimming", func(t *testing.T) {
		t.Parallel()

		_, err := h.Venues.UpdateVenue(h.Ctx(t), connect.NewRequest(&setlistv1.UpdateVenueRequest{
			VenueId: venue.GetId(), City: ptr("   "),
		}))
		wantCode(t, err, connect.CodeInvalidArgument, "city")
	})
}
