package server_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/mertdemirlicakmak/comic-set-tracker/internal/dbtest"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// TestStore_UUIDCodecRoundTrip is the first thing that must pass. sqlc's
// overrides map every uuid column onto github.com/google/uuid.UUID, which pgx
// has no native codec for — it rides the database/sql Valuer/Scanner fallback,
// for scalars AND for the uuid[] parameters four of the queries take. If that
// fallback ever stops working it stops working everywhere at once, and the fix
// is one AfterConnect hook registering a codec, not an edit to twenty queries.
func TestStore_UUIDCodecRoundTrip(t *testing.T) {
	t.Parallel()

	pool, _ := dbtest.NewDB(t)
	st := store.NewStore(pool)
	q := st.Q()
	ctx := t.Context()

	now := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	tagID, bitID, versionID := uuid.New(), uuid.New(), uuid.New()

	tag, err := q.CreateTag(ctx, store.CreateTagParams{ID: tagID, Name: "Aile", CreatedAt: now})
	if err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	if tag.ID != tagID {
		t.Errorf("CreateTag id = %v, want %v", tag.ID, tagID)
	}

	premise := "a scalar text parameter"
	if _, err := q.CreateBit(ctx, store.CreateBitParams{
		ID: bitID, Title: "opener", Premise: &premise,
		EstimatedDurationSec: 300, Status: "draft", CreatedAt: now,
	}); err != nil {
		t.Fatalf("CreateBit: %v", err)
	}

	version, err := q.InsertNextBitVersion(ctx, store.InsertNextBitVersionParams{
		ID: versionID, BitID: bitID, Body: "the bit text", CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("InsertNextBitVersion: %v", err)
	}
	if version.VersionNumber != 1 {
		t.Errorf("first version_number = %d, want 1", version.VersionNumber)
	}
	if _, err := q.SetBitCurrentVersion(ctx, store.SetBitCurrentVersionParams{
		ID: bitID, CurrentVersionID: &versionID,
	}); err != nil {
		t.Fatalf("SetBitCurrentVersion: %v", err)
	}

	// The uuid[] parameter path, which is what the fallback is least likely
	// to handle.
	if err := q.InsertBitTags(ctx, store.InsertBitTagsParams{
		BitID: bitID, TagIds: []uuid.UUID{tagID},
	}); err != nil {
		t.Fatalf("InsertBitTags: %v", err)
	}

	got, err := q.GetBitWithCurrentVersion(ctx, bitID)
	if err != nil {
		t.Fatalf("GetBitWithCurrentVersion: %v", err)
	}
	if diff := cmp.Diff(store.Bit{
		ID: bitID, Title: "opener", Premise: &premise, EstimatedDurationSec: 300,
		Status: "draft", CurrentVersionID: &versionID, CreatedAt: now,
	}, got.Bit); diff != "" {
		t.Errorf("bit mismatch (-want +got):\n%s", diff)
	}
	if got.BitVersion.Body != "the bit text" {
		t.Errorf("body = %q, want %q", got.BitVersion.Body, "the bit text")
	}

	tagRows, err := q.ListTagsForBits(ctx, []uuid.UUID{bitID})
	if err != nil {
		t.Fatalf("ListTagsForBits: %v", err)
	}
	if len(tagRows) != 1 || tagRows[0].BitID != bitID || tagRows[0].Tag.ID != tagID {
		t.Errorf("ListTagsForBits = %+v, want one row for bit %v tag %v", tagRows, bitID, tagID)
	}
}

// TestStore_CreateTagCaseFoldedCollision pins the ON CONFLICT (lower(name))
// inference — expression-index inference is the one piece of CreateTag with no
// fallback, and a silent failure would surface as a 500 rather than as
// already_exists.
func TestStore_CreateTagCaseFoldedCollision(t *testing.T) {
	t.Parallel()

	pool, _ := dbtest.NewDB(t)
	q := store.NewStore(pool).Q()
	ctx := t.Context()
	now := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)

	if _, err := q.CreateTag(ctx, store.CreateTagParams{
		ID: uuid.New(), Name: "Family", CreatedAt: now,
	}); err != nil {
		t.Fatalf("first CreateTag: %v", err)
	}

	// DO NOTHING turns the collision into zero rows, which pgx reports as
	// ErrNoRows — not a 23505 the caller would have to sniff for.
	_, err := q.CreateTag(ctx, store.CreateTagParams{
		ID: uuid.New(), Name: "family", CreatedAt: now,
	})
	if err == nil {
		t.Fatal("second CreateTag succeeded, want no rows from ON CONFLICT DO NOTHING")
	}
	if got := err.Error(); got != "no rows in result set" {
		t.Errorf("second CreateTag error = %q, want pgx.ErrNoRows", got)
	}
}
