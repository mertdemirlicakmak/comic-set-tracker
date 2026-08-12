// Package rpc implements the setlist.v1 Connect services. It sits between the
// generated handlers and internal/store: the request validation protovalidate
// cannot express, transaction boundaries, row->proto conversion, and Connect
// error mapping. internal/server assembles the mux and imports this; this
// never imports internal/server.
//
// idempotency_key is accepted and IGNORED by every RPC here. Spec §6.1/§6.6:
// v1 enforces it only on LogShow. There is deliberately no
// `_ = req.Msg.GetIdempotencyKey()` line — dead code that implies intent.
// The observable consequence is that two CreateBit calls carrying the same key
// create two bits; the frontend disabling submit while a mutation is in flight
// is the whole v1 mitigation.
package rpc

import (
	"fmt"

	"github.com/google/uuid"
)

// The status column's CHECK values (migrations/0001_schema.sql). The proto
// enum is the wire form; these are the storage form, and convert.go is the
// only place they meet.
const (
	statusDraft   = "draft"
	statusActive  = "active"
	statusRetired = "retired"
)

// newID returns a UUIDv7. Time-ordered, so it doubles as the library's sort
// key and the ListBits keyset cursor (spec §6.6).
//
// uuid.NewV7 reads the wall clock internally and cannot be routed through
// internal/clock — google/uuid exposes no injection point. This is the second
// sanctioned exception to the no-time.Now rule, alongside the logging
// middleware's duration measurement: an identifier is not domain time. It is
// also the behaviour we want — ids derived from a frozen x-test-now would tie
// and collapse ListBits' ordering.
func newID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generating id: %w", err)
	}
	return id, nil
}

// parseUUID converts a request field protovalidate has already checked is a
// UUID. A failure here means the interceptor was bypassed, so it is the
// caller's job to report it as invalid_argument on that field.
func parseUUID(field, value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, invalidArgument(field, "must be a UUID")
	}
	return id, nil
}
