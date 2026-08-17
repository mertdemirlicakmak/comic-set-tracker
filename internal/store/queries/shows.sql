-- Every timestamp is a parameter. There is no database clock anywhere in this
-- directory — `make lint` greps for one (spec §9). shows.date is a civil DATE
-- supplied by the client, never derived from now().

-- name: CreateShow :one
INSERT INTO shows (
    id, venue_id, setlist_id, date, show_type,
    slot_duration_sec, audience_size_bucket, notes
) VALUES (
    @id, @venue_id, @setlist_id, @date, @show_type,
    @slot_duration_sec, @audience_size_bucket, @notes
)
RETURNING *;

-- name: GetShow :one
SELECT * FROM shows WHERE id = @id;

-- name: GetShowForUpdate :one
-- LogShow's row lock. The log is a check-then-write — read
-- log_idempotency_key, decide replay vs reject vs write, then insert the
-- performances — and two retries arriving together would otherwise both see
-- NULL and both insert. The UNIQUE constraints on performances would catch
-- that as a 23505, but a lock turns a 500 into the idempotent replay the
-- mobile queue is entitled to (spec §7.2).
SELECT * FROM shows WHERE id = @id FOR UPDATE;

-- name: ListShows :many
-- Reverse chronological (show.proto). date is NOT unique — two sets in one
-- night is the normal case — so the keyset is the compound (date, id) and id
-- breaks the tie. Both descend, so the cursor comparison is a single row-value
-- "<" and stays index-ordered against shows_date_id_idx.
--
-- from_date/to_date are inclusive bounds; venue_id is an optional equality
-- filter. page_limit is ALWAYS page_size + 1.
SELECT s.*
FROM shows s
WHERE (
    sqlc.narg('after_date')::date IS NULL
    OR (s.date, s.id) < (sqlc.narg('after_date')::date, sqlc.narg('after_id')::uuid)
)
  AND (sqlc.narg('venue_id')::uuid IS NULL OR s.venue_id = sqlc.narg('venue_id')::uuid)
  AND (sqlc.narg('from_date')::date IS NULL OR s.date >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR s.date <= sqlc.narg('to_date')::date)
ORDER BY s.date DESC, s.id DESC
LIMIT @page_limit;

-- name: UpdateShow :one
-- Partial update: an absent (NULL) parameter leaves the column alone.
--
-- setlist_id has no set-flag twin on purpose — show.proto says detaching is
-- not supported in v1, so there is no "clear it" state to distinguish.
-- audience_size_bucket and notes DO have one: UNSPECIFIED clears the bucket
-- and an empty string clears the notes, and both reach here as NULL.
UPDATE shows
SET venue_id = coalesce(sqlc.narg('venue_id')::uuid, venue_id),
    setlist_id = coalesce(sqlc.narg('setlist_id')::uuid, setlist_id),
    date = coalesce(sqlc.narg('date')::date, date),
    show_type = coalesce(sqlc.narg('show_type')::text, show_type),
    slot_duration_sec =
        coalesce(sqlc.narg('slot_duration_sec')::integer, slot_duration_sec),
    audience_size_bucket = CASE WHEN @set_audience::boolean
        THEN sqlc.narg('audience_size_bucket')::text ELSE audience_size_bucket END,
    notes = CASE WHEN @set_notes::boolean
        THEN sqlc.narg('notes')::text ELSE notes END
WHERE id = @id
RETURNING *;

-- name: DeleteShow :execrows
-- Only ever reached after GetShowForUpdate has established the show exists and
-- carries no log_idempotency_key, so the row count is a backstop rather than
-- the check: an unlogged show has no performances (LogShow writes the rows and
-- stamps the key in one transaction), and performances.show_id is RESTRICT, so
-- a show with a log cannot be deleted here even if the caller skipped the
-- guard.
DELETE FROM shows WHERE id = @id;

-- name: AttachShowSetlist :one
-- LogShow's write-back half. The logged setlist overrides the planned one
-- (spec §4.1), and the idempotency key is stamped in the same statement so a
-- show can never be marked logged without recording which key did it.
UPDATE shows
SET setlist_id = @setlist_id,
    log_idempotency_key = @log_idempotency_key
WHERE id = @id
RETURNING *;

-- name: InsertPerformances :copyfrom
-- The whole log, as one round trip. Cut rows are included: they are derived
-- server-side from the setlist (spec §6.5) and are ordinary rows by the time
-- they reach here.
--
-- :copyfrom rather than a multi-array unnest because sqlc's parser has no
-- seven-argument unnest, and rather than a loop because a 40-bit set should
-- not be 40 round trips — the same reasoning as InsertSetlistItems.
INSERT INTO performances (
    id, show_id, bit_id, bit_version_id, position, outcome, actual_duration_sec, note
)
VALUES (
    @id, @show_id, @bit_id, @bit_version_id, @position, @outcome, @actual_duration_sec, @note
);

-- name: ListPerformancesForShow :many
-- The log as recorded, in position order — LogShow's response and GetShow's
-- detail view. Covered by performances_show_id_position_key.
SELECT * FROM performances
WHERE show_id = @show_id
ORDER BY position;

-- name: ListCurrentVersionsForBits :many
-- The version snapshot LogShow takes (spec §6.5): the client never sends
-- bit_version_id, so the server reads each bit's current_version_id at log
-- time. One query for the whole set.
--
-- INNER JOIN on bit_versions, so a bit whose current_version_id is somehow
-- NULL simply does not come back and the caller reports it rather than
-- writing a performance row with a fabricated version.
SELECT b.id AS bit_id, v.id AS version_id
FROM bits b
JOIN bit_versions v ON v.id = b.current_version_id
WHERE b.id = ANY(@bit_ids::uuid[]);
