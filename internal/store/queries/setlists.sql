-- Every timestamp is a parameter. There is no database clock anywhere in this
-- directory — `make lint` greps for one (spec §9: time comes from the
-- injected clock so x-test-now stays authoritative).

-- name: CreateSetlist :one
-- version starts at 1 (the column default is spelled out here so the value
-- expected_version is first compared against is visible in the query, not
-- only in the schema).
INSERT INTO setlists (
    id, name, target_duration_sec, version, is_template, created_at
) VALUES (
    @id, @name, @target_duration_sec, 1, @is_template, @created_at
)
RETURNING *;

-- name: GetSetlist :one
SELECT * FROM setlists WHERE id = @id;

-- name: GetSetlistForUpdate :one
-- Row lock. ReorderSetlist reads the version, compares it to
-- expected_version, then rewrites the whole item collection; without the lock
-- two concurrent drags could both pass the check and interleave their
-- delete/insert pairs. DuplicateSetlist takes it on the SOURCE for the same
-- reason: it reads the setlist row and then its items, and a reorder
-- committing between those two reads would produce a copy of a set that never
-- existed.
--
-- UpdateSetlist does NOT use this: its bare UPDATE takes a row lock of its
-- own, so it already orders against a reorder.
SELECT * FROM setlists WHERE id = @id FOR UPDATE;

-- name: ListSetlists :many
-- Keyset on id DESC, exactly as ListBits: ids are UUIDv7, so id DESC is
-- insertion order and stays strictly ordered when x-test-now freezes the
-- clock. Unique, PK-indexed, one-column cursor, no new index.
--
-- page_limit is ALWAYS page_size + 1: the extra row decides next_page_token
-- with no COUNT and no trailing empty page.
SELECT s.*
FROM setlists s
WHERE (sqlc.narg('after_id')::uuid IS NULL OR s.id < sqlc.narg('after_id')::uuid)
  AND (sqlc.narg('is_template')::boolean IS NULL
       OR s.is_template = sqlc.narg('is_template')::boolean)
ORDER BY s.id DESC
LIMIT @page_limit;

-- name: UpdateSetlist :one
-- Partial update: an absent (NULL) parameter leaves the column alone. Every
-- mutation bumps version, so an UpdateSetlist between a client's GetSetlist
-- and its ReorderSetlist correctly invalidates the reorder — the name and the
-- item list are one optimistic-concurrency unit, not two (spec §6.4).
--
-- target_duration_sec needs no set-flag twin the way bits.premise does: 0
-- means "no target" (setlist.proto), so there is no NULL to distinguish it
-- from and coalesce is the whole story.
UPDATE setlists
SET name = coalesce(sqlc.narg('name')::text, name),
    target_duration_sec =
        coalesce(sqlc.narg('target_duration_sec')::integer, target_duration_sec),
    is_template = coalesce(sqlc.narg('is_template')::boolean, is_template),
    version = version + 1
WHERE id = @id
RETURNING *;

-- name: BumpSetlistVersion :one
-- ReorderSetlist's write half. Separate from UpdateSetlist because a reorder
-- changes no scalar column and passing four NULLs to say so would read as an
-- accident.
UPDATE setlists SET version = version + 1
WHERE id = @id
RETURNING *;

-- name: DeleteSetlist :execrows
-- Zero rows means the setlist did not exist. Items are removed first by
-- DeleteSetlistItems in the same transaction — setlist_items.setlist_id is ON
-- DELETE RESTRICT, so this fails otherwise. shows.setlist_id is SET NULL and
-- needs nothing here: a show outlives the plan it was built from (spec §4.1).
DELETE FROM setlists WHERE id = @id;

-- name: DeleteSetlistItems :exec
-- The first half of the full-collection replace (spec §6.4) and of
-- DeleteSetlist.
DELETE FROM setlist_items WHERE setlist_id = @setlist_id;

-- name: InsertSetlistItems :copyfrom
-- The second half of the replace, as one round trip. DeleteSetlistItems ran
-- first in the same transaction, so neither UNIQUE (setlist_id, bit_id) nor
-- UNIQUE (setlist_id, position) can be violated by a row this insert is also
-- writing — the proto's CEL rule already rejects a duplicate bit_id in the
-- request, and positions come from the list index.
--
-- :copyfrom rather than a multi-array unnest because sqlc's parser has no
-- four-argument unnest, and rather than a loop because a 200-bit setlist
-- should not be 200 round trips. It keeps note as a real nullable *string
-- instead of an empty-string sentinel; the caller NULLs it through
-- nullableText, like every other optional text field (spec §6.6).
INSERT INTO setlist_items (id, setlist_id, bit_id, position, note)
VALUES (@id, @setlist_id, @bit_id, @position, @note);

-- name: ListSetlistItemsForSetlists :many
-- Batch item load for a whole ListSetlists page — one query, never one per
-- setlist. Also used for the single-setlist paths with a one-element array, so
-- there is only one join to maintain (the shape ListTagsForBits established).
--
-- Inner join on bits is safe: setlist_items.bit_id is ON DELETE RESTRICT and
-- nothing in v1 hard-deletes a bit. Archived bits are deliberately NOT
-- filtered — one on a setlist stays there and still counts toward its
-- duration; the builder flags it from bit.archived_at (spec §4.1).
SELECT sqlc.embed(si), sqlc.embed(b)
FROM setlist_items si
JOIN bits b ON b.id = si.bit_id
WHERE si.setlist_id = ANY(@setlist_ids::uuid[])
ORDER BY si.setlist_id, si.position;
