-- name: InsertNextBitVersion :one
-- Allocates the next version_number in one statement. Over an empty set the
-- aggregate still returns one row, so coalesce(max, 0) + 1 = 1 and CreateBit
-- uses this same query for version 1 — 1-based numbering falls out (spec
-- §6.6).
--
-- Callers MUST hold the bit's row lock (GetBitForUpdate) in the same
-- transaction. Without it two concurrent edits read the same max and one dies
-- on bit_versions_bit_id_version_number_key — safe, but a 500.
--
-- Every parameter is explicitly cast: in the INSERT ... SELECT form sqlc does
-- not infer parameter types from the target column list.
INSERT INTO bit_versions (id, bit_id, version_number, body, note, created_at)
SELECT @id::uuid,
       @bit_id::uuid,
       coalesce(max(v.version_number), 0) + 1,
       @body::text,
       sqlc.narg('note')::text,
       @created_at::timestamptz
FROM bit_versions v
WHERE v.bit_id = @bit_id::uuid
RETURNING *;

-- name: ListBitVersions :many
-- Newest first (bit.proto). version_number is UNIQUE per bit, so it is a total
-- ordering key on its own and — unlike created_at — cannot be frozen by the
-- test clock. page_limit is page_size + 1.
SELECT *
FROM bit_versions
WHERE bit_id = @bit_id
  AND (sqlc.narg('after_version_number')::integer IS NULL
       OR version_number < sqlc.narg('after_version_number')::integer)
ORDER BY version_number DESC
LIMIT @page_limit;

-- name: ListBitVersionsByIDs :many
-- DiffBitVersions. NOT filtered by bit_id on purpose: "does not exist"
-- (not_found) and "belongs to another bit" (invalid_argument) are different
-- errors and spec §6.2 mandates both.
--
-- ROW ORDER IS UNSPECIFIED and `= ANY` DEDUPLICATES. Callers MUST index the
-- result by row.ID and look each id up explicitly — never by position, never
-- by len(rows) == 2. from == to is legal and returns one row.
SELECT * FROM bit_versions WHERE id = ANY(@version_ids::uuid[]);
