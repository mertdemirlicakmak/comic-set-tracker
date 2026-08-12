-- 0004_show_constraints.sql — the milestone-5 tables, finishing what 0002 and
-- 0003 said they would ("shows/performances get the same treatment in
-- milestone 5"). Same argument as both: these enforce the rules the protos
-- state at the layer that still holds when protovalidate is not in the path —
-- fixtures, TestService.Seed, psql — and responses are never validated, so a
-- bad row would otherwise reach the wire unchallenged.
--
-- Text lengths stay unconstrained for 0002's reason: a 23514 cannot be mapped
-- back to a field path as cleanly as a protovalidate violation.
--
-- Two of the changes below are NOT range checks. They are the two places
-- where 0001's schema and the protos disagree, and milestone 5 is where that
-- has to be settled rather than papered over in Go.

-- +goose Up

-- venues.city was nullable; Venue.city is a required string with min_len 1,
-- as is CreateVenueRequest.city. There is no wire representation of a NULL
-- city, so a NULL row could only ever come back as "" and fail the response's
-- own rule. Safe to tighten now: nothing has ever written this table, because
-- VenueService was Unimplemented until this milestone.
ALTER TABLE venues
    ALTER COLUMN city SET NOT NULL;

-- LogShow is the one RPC where the server enforces idempotency (spec §6.1,
-- decision 27), and v1 allows exactly one log per show (§6.5). Both rules need
-- the same fact remembered: which key wrote this show's log.
--
-- NULL means "not yet logged". A second LogShow carrying THIS key is a retry
-- and replays the stored result; any other key is the second-log case and is
-- failed_precondition. Without the column the two are indistinguishable, and
-- the retry the mobile flow depends on (§7.2, "queue and retry on failure")
-- would fail the moment the first attempt actually landed.
ALTER TABLE shows
    ADD COLUMN log_idempotency_key text;

ALTER TABLE shows
    ADD CONSTRAINT shows_slot_duration_sec_check
    CHECK (slot_duration_sec BETWEEN 0 AND 21600);

-- 1-based, like the wire field. Positions come from the setlist's own
-- positions and then from an append counter, so a zero here means the log
-- transaction is off by one.
ALTER TABLE performances
    ADD CONSTRAINT performances_position_check
    CHECK (position >= 1);

-- Capture arrives at v1.5; the column exists now and the range is the proto's,
-- so the value cannot drift in ahead of the feature.
ALTER TABLE performances
    ADD CONSTRAINT performances_actual_duration_sec_check
    CHECK (actual_duration_sec IS NULL
           OR actual_duration_sec BETWEEN 0 AND 7200);

-- ListShows is reverse chronological with a keyset on (date, id): date is not
-- unique — two sets in one night is the normal case — so id breaks the tie and
-- keeps the cursor total. Without this index that ordering is a sort of the
-- whole table on every page.
CREATE INDEX shows_date_id_idx ON shows (date DESC, id DESC);

-- Filtering by venue is the other half of ListShows.
CREATE INDEX shows_venue_id_idx ON shows (venue_id);

-- performances is already covered show-wards by its two UNIQUE constraints
-- (show_id, bit_id) and (show_id, position). What is not covered is the
-- reverse direction — "every performance of this bit" — which is
-- ListBitPerformances at v1.5 and, today, the FK's RESTRICT check. Cheap now,
-- exactly as 0003 argued for setlist_items_bit_id_idx.
CREATE INDEX performances_bit_id_idx ON performances (bit_id);

-- +goose Down

DROP INDEX performances_bit_id_idx;
DROP INDEX shows_venue_id_idx;
DROP INDEX shows_date_id_idx;

ALTER TABLE performances DROP CONSTRAINT performances_actual_duration_sec_check;
ALTER TABLE performances DROP CONSTRAINT performances_position_check;

ALTER TABLE shows DROP CONSTRAINT shows_slot_duration_sec_check;
ALTER TABLE shows DROP COLUMN log_idempotency_key;

ALTER TABLE venues ALTER COLUMN city DROP NOT NULL;
