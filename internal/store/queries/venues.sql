-- Every timestamp is a parameter. There is no database clock anywhere in this
-- directory — `make lint` greps for one (spec §9: time comes from the
-- injected clock so x-test-now stays authoritative). Venues carry none at
-- all: the entity is a name, a city, a room type and a note.

-- name: CreateVenue :one
INSERT INTO venues (id, name, city, room_type, notes)
VALUES (@id, @name, @city, @room_type, @notes)
RETURNING *;

-- name: GetVenue :one
-- CreateShow and UpdateShow resolve venue_id through this so an unknown venue
-- is not_found on the field rather than a 23503 from the FK.
SELECT * FROM venues WHERE id = @id;

-- name: ListVenues :many
-- Ordered by folded name, like ListTags: a venue list is read alphabetically,
-- and insertion order tells nobody anything.
--
-- name_folded is the cursor's first half and it MUST come from the database,
-- for ListTags' reason: Go's strings.ToLower and Postgres lower() are
-- different functions, so a Go-computed cursor is not guaranteed to be a
-- member of this ORDER BY's key space and pages would repeat or skip rows —
-- on exactly the Turkish names this app's material is full of.
--
-- Unlike tags, lower(name) is NOT unique here: two rooms can share a name in
-- different cities. So the keyset is the compound (lower(name), id) and the
-- comparison is a single row-value ">".
--
-- page_limit is ALWAYS page_size + 1: the extra row decides next_page_token
-- with no COUNT and no trailing empty page.
SELECT v.*, lower(v.name) AS name_folded
FROM venues v
WHERE (
    sqlc.narg('after_name_folded')::text IS NULL
    OR (lower(v.name), v.id) > (sqlc.narg('after_name_folded')::text, sqlc.narg('after_id')::uuid)
)
ORDER BY lower(v.name), v.id
LIMIT @page_limit;

-- name: UpdateVenue :one
-- Partial update: an absent (NULL) parameter leaves the column alone.
--
-- notes needs a set-flag twin because it is the one field with three states —
-- leave alone, set to a value, and clear. An empty string clears it (the
-- proto says so), and the handler NULLs it through nullableText, so
-- coalesce alone cannot tell "clear it" from "do not touch it".
UPDATE venues
SET name = coalesce(sqlc.narg('name')::text, name),
    city = coalesce(sqlc.narg('city')::text, city),
    room_type = coalesce(sqlc.narg('room_type')::text, room_type),
    notes = CASE WHEN @set_notes::boolean THEN sqlc.narg('notes')::text ELSE notes END
WHERE id = @id
RETURNING *;
