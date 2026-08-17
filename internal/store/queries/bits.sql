-- Every timestamp is a parameter. There is no database clock anywhere in this
-- directory — `make lint` greps for one (spec §9: time comes from the
-- injected clock so x-test-now stays authoritative).

-- name: CreateBit :one
-- current_version_id is left NULL and set by SetBitCurrentVersion in the same
-- transaction; bits <-> bit_versions is a non-deferrable circular FK, so this
-- is the only legal order. An absent-or-blank premise arrives as a nil
-- *string.
INSERT INTO bits (
    id, title, premise, estimated_duration_sec, status,
    current_version_id, created_at, archived_at
) VALUES (
    @id, @title, @premise, @estimated_duration_sec, @status,
    NULL, @created_at, NULL
)
RETURNING *;

-- name: SetBitCurrentVersion :one
UPDATE bits SET current_version_id = @current_version_id
WHERE id = @id
RETURNING *;

-- name: BitExists :one
SELECT EXISTS (SELECT 1 FROM bits WHERE id = @id);

-- name: GetBitForUpdate :one
-- Row lock. Serializes CreateBitVersion's version-number allocation and orders
-- UpdateBit/ArchiveBit against it. FOR UPDATE, not FOR NO KEY UPDATE: FOR
-- UPDATE conflicts with the FOR KEY SHARE another transaction takes when its
-- bit_versions insert checks the FK, so it serializes even a caller that
-- forgot to lock.
SELECT * FROM bits WHERE id = @id FOR UPDATE;

-- name: GetBitWithCurrentVersion :one
-- Inner join is safe: CreateBit sets current_version_id in the same
-- transaction that inserts version 1, so a committed bit always has one. The
-- caller still disambiguates ErrNoRows with BitExists — a broken invariant
-- must surface as internal, not as a not_found lie.
SELECT sqlc.embed(b), sqlc.embed(v)
FROM bits b
JOIN bit_versions v ON v.id = b.current_version_id
WHERE b.id = @id;

-- name: ListBits :many
-- Keyset on id DESC. Ids are UUIDv7 (48-bit big-endian ms + a monotonic
-- counter) and Postgres compares uuid bytewise, so id DESC IS insertion order
-- — and unlike created_at it stays strictly ordered when x-test-now freezes or
-- rewinds the clock. Unique, PK-indexed, one-column cursor, no new index.
--
-- page_limit is ALWAYS page_size + 1: the extra row decides next_page_token
-- with no COUNT and no trailing empty page.
SELECT b.*
FROM bits b
WHERE (sqlc.narg('after_id')::uuid IS NULL OR b.id < sqlc.narg('after_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR b.status = sqlc.narg('status')::text)
  AND (@include_archived::boolean OR b.archived_at IS NULL)
  -- "carries ALL of the given tags", as relational division: a bit passes when
  -- there is no wanted tag it lacks. An empty array unnests to zero rows, so
  -- the clause degrades to TRUE — no cardinality guard, and a nil Go slice
  -- cannot silently return zero rows.
  AND NOT EXISTS (
      SELECT 1
      FROM unnest(@tag_ids::uuid[]) AS want (tag_id)
      WHERE NOT EXISTS (
          SELECT 1 FROM bit_tags bt
          WHERE bt.bit_id = b.id AND bt.tag_id = want.tag_id
      )
  )
ORDER BY b.id DESC
LIMIT @page_limit;

-- name: UpdateBit :one
-- Partial update: an absent (NULL) parameter leaves the column alone. premise
-- needs the extra boolean because "absent" and "clear to NULL" are different
-- requests (bit.proto: an empty premise string clears it), and coalesce cannot
-- express "set to NULL".
UPDATE bits
SET title = coalesce(sqlc.narg('title')::text, title),
    premise = CASE
                  WHEN @set_premise::boolean THEN sqlc.narg('premise')::text
                  ELSE premise
              END,
    estimated_duration_sec =
        coalesce(sqlc.narg('estimated_duration_sec')::integer, estimated_duration_sec),
    status = coalesce(sqlc.narg('status')::text, status)
WHERE id = @id
RETURNING *;

-- name: ArchiveBit :one
-- Idempotent: coalesce keeps the first stamp, so a retried archive is a no-op
-- rather than a rewritten archival date or a spurious failed_precondition.
-- Zero rows means the bit does not exist.
UPDATE bits
SET archived_at = coalesce(archived_at, @archived_at::timestamptz)
WHERE id = @id
RETURNING *;

-- name: ListBitsByIDs :many
-- The bits a show's log names, for GetShow's performances (spec §6.5). Not
-- ListBits with a filter: a logged bit may since have been archived or dropped
-- from any list the screen holds, and the record still has to render its
-- title. Archived bits are therefore included, exactly as ListExistingBitIDs
-- includes them and for the same reason.
--
-- Ordered so a response is byte-stable across calls; the caller looks rows up
-- by id, so the order itself carries no meaning.
SELECT * FROM bits WHERE id = ANY(@bit_ids::uuid[]) ORDER BY id;

-- name: ListExistingBitIDs :many
-- Existence check for ReorderSetlist's item list. Resolving explicitly rather
-- than leaning on setlist_items' FK is the only way to name the offending
-- index (items[3].bit_id) instead of a constraint, and it runs before the
-- delete half of the replace, so an unknown bit rolls nothing back.
--
-- Archived bits are included on purpose: a reorder resends the whole
-- collection, so excluding them would delete every archived bit from the
-- setlist on the next drag (spec §4.1).
SELECT id FROM bits WHERE id = ANY(@bit_ids::uuid[]);
