package clock_test

import (
	"context"
	"testing"
	"time"

	"github.com/mertdemirlicakmak/comic-set-tracker/internal/clock"
)

func TestReal_TracksWallClock(t *testing.T) {
	t.Parallel()

	before := time.Now()
	got := clock.Real().Now()
	after := time.Now()

	if got.Before(before) || got.After(after) {
		t.Errorf("Real().Now() = %v, want between %v and %v", got, before, after)
	}
}

func TestFixed_ReturnsFrozenTime(t *testing.T) {
	t.Parallel()

	frozen := time.Date(2026, 3, 1, 21, 30, 0, 0, time.UTC)
	c := clock.Fixed(frozen)

	if got := c.Now(); !got.Equal(frozen) {
		t.Errorf("Fixed(%v).Now() = %v, want %v", frozen, got, frozen)
	}
	// Still frozen on a second read.
	if got := c.Now(); !got.Equal(frozen) {
		t.Errorf("second Fixed(%v).Now() = %v, want %v", frozen, got, frozen)
	}
}

func TestFromContext_ReturnsInjectedClock(t *testing.T) {
	t.Parallel()

	frozen := time.Date(2026, 7, 4, 23, 15, 0, 0, time.UTC)
	ctx := clock.NewContext(context.Background(), clock.Fixed(frozen))

	if got := clock.FromContext(ctx).Now(); !got.Equal(frozen) {
		t.Errorf("FromContext(ctx).Now() = %v, want injected %v", got, frozen)
	}
}

func TestFromContext_FallsBackToRealClock(t *testing.T) {
	t.Parallel()

	before := time.Now()
	got := clock.FromContext(context.Background()).Now()
	after := time.Now()

	if got.Before(before) || got.After(after) {
		t.Errorf("FromContext(background).Now() = %v, want real time between %v and %v",
			got, before, after)
	}
}
