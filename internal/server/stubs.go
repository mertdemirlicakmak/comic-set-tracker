package server

import (
	"github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1/setlistv1connect"
)

// Milestone 0 stubs. Every v1 service is registered so routing, auth, and
// protovalidate are real end to end, but each RPC answers CodeUnimplemented
// via the embedded generated Unimplemented handlers. Milestone 1+ replaces
// these one service at a time.

type bitService struct {
	setlistv1connect.UnimplementedBitServiceHandler
}

type setlistService struct {
	setlistv1connect.UnimplementedSetlistServiceHandler
}

type tagService struct {
	setlistv1connect.UnimplementedTagServiceHandler
}

type venueService struct {
	setlistv1connect.UnimplementedVenueServiceHandler
}

type showService struct {
	setlistv1connect.UnimplementedShowServiceHandler
}
