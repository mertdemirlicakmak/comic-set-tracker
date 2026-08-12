package server_test

import (
	"testing"

	"connectrpc.com/connect"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
)

// TestScope_UnbuiltServicesUnimplemented pins the milestone boundary from the
// outside. Every request below passes protovalidate, so a CodeUnimplemented
// really is the handler answering rather than the interceptor rejecting — and
// the day one of these starts returning something else, this test is the
// reminder to move it out of the list.
//
// It uses the bare harness, so it needs no Docker and runs under
// `make test-unit` too.
func TestScope_UnbuiltServicesUnimplemented(t *testing.T) {
	t.Parallel()

	h := newBareHarness(t)
	client := h.HTTP
	ctx := h.Ctx(t)

	venues := setlistv1connect.NewVenueServiceClient(client, h.URL)
	shows := setlistv1connect.NewShowServiceClient(client, h.URL)

	const (
		someUUID  = "01950000-0000-7000-8000-000000000001"
		otherUUID = "01950000-0000-7000-8000-000000000002"
	)

	tests := []struct {
		name string
		call func() error
	}{
		{"VenueService.CreateVenue", func() error {
			_, err := venues.CreateVenue(ctx, connect.NewRequest(&setlistv1.CreateVenueRequest{
				Name: "the cellar", City: "Istanbul",
				RoomType: setlistv1.RoomType_ROOM_TYPE_CLUB,
			}))
			return err
		}},
		{"VenueService.ListVenues", func() error {
			_, err := venues.ListVenues(ctx, connect.NewRequest(&setlistv1.ListVenuesRequest{}))
			return err
		}},
		{"ShowService.CreateShow", func() error {
			_, err := shows.CreateShow(ctx, connect.NewRequest(&setlistv1.CreateShowRequest{
				VenueId: someUUID, Date: "2026-03-01",
				ShowType: setlistv1.ShowType_SHOW_TYPE_LINEUP,
			}))
			return err
		}},
		{"ShowService.LogShow", func() error {
			_, err := shows.LogShow(ctx, connect.NewRequest(&setlistv1.LogShowRequest{
				ShowId: someUUID, SetlistId: otherUUID, IdempotencyKey: "k",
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
