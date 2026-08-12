-- name: ListTagsForBits :many
-- Batch tag load for a whole ListBits page — one query, never one per bit.
-- Also used for the single-bit paths with a one-element array, so there is
-- only one join to maintain.
SELECT bt.bit_id, sqlc.embed(t)
FROM bit_tags bt
JOIN tags t ON t.id = bt.tag_id
WHERE bt.bit_id = ANY(@bit_ids::uuid[])
ORDER BY bt.bit_id, lower(t.name);

-- name: DeleteBitTags :exec
DELETE FROM bit_tags WHERE bit_id = @bit_id;

-- name: InsertBitTags :exec
-- No ON CONFLICT: DeleteBitTags ran first in the same transaction and the
-- proto enforces repeated.unique on tag_ids. An empty array inserts nothing,
-- which is exactly "clear all tags".
INSERT INTO bit_tags (bit_id, tag_id)
SELECT @bit_id::uuid, t.tag_id
FROM unnest(@tag_ids::uuid[]) AS t (tag_id);
