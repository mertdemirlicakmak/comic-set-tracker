-- 0003_setlist_constraints.sql — the range invariants 0001 left to the
-- application, for the milestone-2 tables. Same argument as 0002: these
-- enforce the rules the protos state at the layer that still holds when
-- protovalidate is not in the path (fixtures, TestService.Seed, psql), and
-- responses are never validated, so a bad row would otherwise reach the wire
-- unchallenged.
--
-- Text lengths stay unconstrained here for 0002's reason: a 23514 cannot be
-- mapped back to a field path as cleanly as a protovalidate violation.
--
-- shows/performances get the same treatment in milestone 5.

-- +goose Up

ALTER TABLE setlists
    ADD CONSTRAINT setlists_target_duration_sec_check
    CHECK (target_duration_sec BETWEEN 0 AND 21600);

-- Starts at 1 and only ever increments (spec §6.4). A version below 1 would
-- make expected_version unmatchable and strand the setlist.
ALTER TABLE setlists
    ADD CONSTRAINT setlists_version_check
    CHECK (version >= 1);

-- 1-based, like the wire field. The full-replace transaction assigns these
-- from the list index, so a zero here means the writer is off by one.
ALTER TABLE setlist_items
    ADD CONSTRAINT setlist_items_position_check
    CHECK (position >= 1);

-- ReorderSetlist's read path joins items to bits and orders by position; the
-- UNIQUE (setlist_id, position) index already covers that. What is NOT
-- covered is the reverse direction — "which setlists is this bit on" — which
-- DeleteSetlist does not need but the builder's archived-bit flagging and
-- milestone 5's show prefill both will. Cheap now, and it keeps the FK's
-- RESTRICT check off a sequential scan.
CREATE INDEX setlist_items_bit_id_idx ON setlist_items (bit_id);

-- +goose Down

DROP INDEX setlist_items_bit_id_idx;

ALTER TABLE setlist_items DROP CONSTRAINT setlist_items_position_check;
ALTER TABLE setlists DROP CONSTRAINT setlists_version_check;
ALTER TABLE setlists DROP CONSTRAINT setlists_target_duration_sec_check;
