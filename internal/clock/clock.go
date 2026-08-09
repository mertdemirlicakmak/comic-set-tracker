// Package clock provides the injectable clock required by spec §9: server
// code never calls time.Now directly, it asks the Clock carried in the
// request context. The x-test-now header (honored only when APP_ENV=test)
// injects a fixed clock, making anything date-sensitive deterministic.
package clock

import (
	"context"
	"time"
)

// Clock supplies the current time.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// Real returns the wall clock.
func Real() Clock { return realClock{} }

type fixedClock struct {
	t time.Time
}

func (c fixedClock) Now() time.Time { return c.t }

// Fixed returns a clock frozen at t. Used by the x-test-now middleware.
func Fixed(t time.Time) Clock { return fixedClock{t: t} }

type contextKey struct{}

// NewContext returns a copy of ctx carrying c.
func NewContext(ctx context.Context, c Clock) context.Context {
	return context.WithValue(ctx, contextKey{}, c)
}

// FromContext returns the Clock carried by ctx, falling back to the real
// clock when none was injected.
func FromContext(ctx context.Context) Clock {
	if c, ok := ctx.Value(contextKey{}).(Clock); ok {
		return c
	}
	return Real()
}
