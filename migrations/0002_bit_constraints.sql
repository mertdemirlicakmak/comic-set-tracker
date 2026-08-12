-- 0002_bit_constraints.sql — range invariants 0001 left to the application.
--
-- 0001 is applied and immutable, so these arrive as a new migration. They
-- enforce the same rules the protos state, at the layer that still holds when
-- protovalidate is not in the path: fixtures, TestService.Seed, psql. Response
-- messages are never validated (the Connect validate interceptor is built
-- without WithValidateResponses), so a bad row would otherwise reach the wire
-- unchallenged.
--
-- Milestone-1 tables only. setlists/setlist_items/shows/performances get the
-- same treatment in milestones 2 and 5, alongside the transactions that have
-- to satisfy them.
--
-- Text lengths are deliberately NOT constrained here: protovalidate is the
-- gate for those, and a 23514 cannot be mapped back to a field path as cleanly
-- as a protovalidate violation. Range checks earn their keep because their
-- failure mode is silent corruption, not a rejected write.
--
-- No new indexes: ListBits keysets on id (bits_pkey), ListBitVersions scans
-- bit_versions_bit_id_version_number_key backwards, ListTags orders and
-- cursors on tags_name_lower_key, and bit_tags is covered by its PK plus
-- bit_tags_tag_id_idx.

-- +goose Up

ALTER TABLE bit_versions
    ADD CONSTRAINT bit_versions_version_number_check
    CHECK (version_number >= 1);

ALTER TABLE bits
    ADD CONSTRAINT bits_estimated_duration_sec_check
    CHECK (estimated_duration_sec BETWEEN 0 AND 7200);

-- +goose Down

ALTER TABLE bits DROP CONSTRAINT bits_estimated_duration_sec_check;
ALTER TABLE bit_versions DROP CONSTRAINT bit_versions_version_number_check;
