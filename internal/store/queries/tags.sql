-- name: CreateTag :one
-- Case-folded uniqueness is the tags_name_lower_key expression index from
-- 0001. DO NOTHING turns a collision into zero rows (pgx.ErrNoRows) instead of
-- a 23505 the caller has to sniff, with no TOCTOU window; the RPC maps that to
-- already_exists. The stored name keeps the caller's casing.
INSERT INTO tags (id, name, created_at)
VALUES (@id, @name, @created_at)
ON CONFLICT (lower(name)) DO NOTHING
RETURNING *;

-- name: ListTags :many
-- name_folded is the pagination cursor and it MUST come from the database:
-- Go's strings.ToLower and Postgres lower() are different functions, so a
-- Go-computed cursor is not guaranteed to be a member of this ORDER BY's key
-- space and pages would repeat or skip rows — on exactly the Turkish tag names
-- spec §4.1 uses as its worked example.
--
-- starts_with(), not LIKE: a user-typed % or _ in an autocomplete box would be
-- a wildcard, and escaping it correctly is a bug farm. At a few hundred tags
-- the loss of a btree prefix scan is irrelevant.
--
-- lower(name) is UNIQUE (tags_name_lower_key), so it is a total ordering key
-- and the cursor is one value. page_limit is page_size + 1.
SELECT t.*, lower(t.name) AS name_folded
FROM tags t
WHERE (@query::text = '' OR starts_with(lower(t.name), lower(@query::text)))
  AND (sqlc.narg('after_name_folded')::text IS NULL
       OR lower(t.name) > sqlc.narg('after_name_folded')::text)
ORDER BY lower(t.name)
LIMIT @page_limit;

-- name: ListTagsByIDs :many
-- Existence check for CreateBit/UpdateBit's tag_ids, and the source of the
-- Bit.tags field on their responses — no re-read after the write. Ordered to
-- match ListTagsForBits so a bit's tag list is identical however it was loaded
-- (spec §6.6).
SELECT * FROM tags
WHERE id = ANY(@tag_ids::uuid[])
ORDER BY lower(name);
