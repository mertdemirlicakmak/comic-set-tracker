package server

import (
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
)

// Services not yet built. Each is registered so routing, auth, and
// protovalidate are real end to end, but every RPC answers CodeUnimplemented
// via the embedded generated handler. Later milestones replace these one
// service at a time.
//
// BitService and TagService left this file at milestone 1, SetlistService at
// milestone 2 — see internal/rpc.

type venueService struct {
	setlistv1connect.UnimplementedVenueServiceHandler
}

type showService struct {
	setlistv1connect.UnimplementedShowServiceHandler
}
