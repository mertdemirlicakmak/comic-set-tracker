-- 0001_schema.sql — full v1 schema (spec §4.1).
--
-- Conventions:
--   * IDs are app-generated UUIDv7 — uuid PKs with NO defaults on purpose.
--   * Timestamps are supplied by the app through the injected clock (spec §9),
--     so created_at columns have NO "DEFAULT now()" — the DB clock would
--     bypass x-test-now determinism.
--   * Enum-ish columns are text + CHECK, not Postgres enums — cheaper to
--     evolve (adding a value is a constraint swap, not a type migration).
--   * ON DELETE is RESTRICT everywhere except shows.setlist_id (SET NULL):
--     nothing in v1 hard-deletes bits/venues/shows; setlists ARE deletable,
--     and shows are the durable record.

-- +goose Up

CREATE TABLE bits (
    id                     uuid PRIMARY KEY,
    title                  text NOT NULL,
    premise                text,
    estimated_duration_sec integer NOT NULL,
    status                 text NOT NULL
        CONSTRAINT bits_status_check
        CHECK (status IN ('draft', 'active', 'retired')),
    -- FK added below via ALTER TABLE: bits <-> bit_versions is circular.
    -- Nullable because the bit row is inserted first, its first version
    -- second, and then this pointer is updated.
    current_version_id     uuid,
    created_at             timestamptz NOT NULL,
    -- Orthogonal to status (spec §4.1): archived hides from library/picker,
    -- retired is a statement about the material.
    archived_at            timestamptz
);

CREATE TABLE tags (
    id         uuid PRIMARY KEY,
    name       text NOT NULL,
    created_at timestamptz NOT NULL
);

-- Unique case-folded (spec §4.1): "Family" and "family" are the same tag.
CREATE UNIQUE INDEX tags_name_lower_key ON tags (lower(name));

CREATE TABLE bit_tags (
    bit_id uuid NOT NULL REFERENCES bits (id) ON DELETE RESTRICT,
    tag_id uuid NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
    PRIMARY KEY (bit_id, tag_id)
);

-- The PK covers bit -> tags; this covers tag -> bits (ListBits tag filter,
-- DeleteTag's in-use check, MergeTags reassignment).
CREATE INDEX bit_tags_tag_id_idx ON bit_tags (tag_id);

CREATE TABLE bit_versions (
    id             uuid PRIMARY KEY,
    bit_id         uuid NOT NULL REFERENCES bits (id) ON DELETE RESTRICT,
    version_number integer NOT NULL,
    body           text NOT NULL,
    note           text,
    created_at     timestamptz NOT NULL,
    CONSTRAINT bit_versions_bit_id_version_number_key
        UNIQUE (bit_id, version_number)
);

ALTER TABLE bits
    ADD CONSTRAINT bits_current_version_id_fkey
    FOREIGN KEY (current_version_id)
    REFERENCES bit_versions (id) ON DELETE RESTRICT;

CREATE TABLE venues (
    id        uuid PRIMARY KEY,
    name      text NOT NULL,
    city      text,
    room_type text NOT NULL
        CONSTRAINT venues_room_type_check
        CHECK (room_type IN
            ('club', 'bar', 'theatre', 'open_mic', 'corporate', 'other')),
    notes     text
);

CREATE TABLE setlists (
    id                  uuid PRIMARY KEY,
    name                text NOT NULL,
    target_duration_sec integer NOT NULL,
    -- Optimistic concurrency (spec §6.4): incremented on every mutation,
    -- checked against expected_version; mismatch -> failed_precondition.
    version             integer NOT NULL DEFAULT 1,
    is_template         boolean NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL
);

CREATE TABLE setlist_items (
    id         uuid PRIMARY KEY,
    setlist_id uuid NOT NULL REFERENCES setlists (id) ON DELETE RESTRICT,
    bit_id     uuid NOT NULL REFERENCES bits (id) ON DELETE RESTRICT,
    position   integer NOT NULL,
    note       text,
    -- A bit appears at most once per setlist (spec §4.1); positions never
    -- collide. Membership is replaced wholesale — delete + insert in one
    -- transaction (spec §6.4) — so plain non-deferrable constraints are fine.
    CONSTRAINT setlist_items_setlist_id_bit_id_key
        UNIQUE (setlist_id, bit_id),
    CONSTRAINT setlist_items_setlist_id_position_key
        UNIQUE (setlist_id, position)
);

CREATE TABLE shows (
    id                   uuid PRIMARY KEY,
    venue_id             uuid NOT NULL REFERENCES venues (id) ON DELETE RESTRICT,
    -- The planned setlist, attached before logging (spec §4.1). Setlists are
    -- deletable; shows are the durable record — hence SET NULL, not RESTRICT.
    setlist_id           uuid REFERENCES setlists (id) ON DELETE SET NULL,
    -- Civil date, not a timestamp (spec §4.1): a 23:30 gig belongs to the
    -- night it happened, not to tomorrow.
    date                 date NOT NULL,
    show_type            text NOT NULL
        CONSTRAINT shows_show_type_check
        CHECK (show_type IN ('lineup', 'solo', 'open_mic', 'taping')),
    slot_duration_sec    integer NOT NULL,
    audience_size_bucket text
        CONSTRAINT shows_audience_size_bucket_check
        CHECK (audience_size_bucket IN
            ('under_20', '20_50', '50_100', '100_250', 'over_250')),
    notes                text
);

-- The fact table (spec §4.1): one row per bit on the setlist at one show,
-- cut rows included (derived server-side, spec §6.5).
CREATE TABLE performances (
    id                  uuid PRIMARY KEY,
    show_id             uuid NOT NULL REFERENCES shows (id) ON DELETE RESTRICT,
    bit_id              uuid NOT NULL REFERENCES bits (id) ON DELETE RESTRICT,
    -- Snapshotted server-side at log time (spec §6.5).
    bit_version_id      uuid NOT NULL REFERENCES bit_versions (id) ON DELETE RESTRICT,
    position            integer NOT NULL,
    outcome             text NOT NULL
        CONSTRAINT performances_outcome_check
        CHECK (outcome IN ('killed', 'worked', 'soft', 'died', 'cut')),
    actual_duration_sec integer,
    note                text,
    CONSTRAINT performances_show_id_bit_id_key
        UNIQUE (show_id, bit_id),
    CONSTRAINT performances_show_id_position_key
        UNIQUE (show_id, position)
);

-- +goose Down

DROP TABLE performances;
DROP TABLE setlist_items;
DROP TABLE shows;
DROP TABLE setlists;
DROP TABLE venues;

-- Break the bits <-> bit_versions cycle before dropping either side.
ALTER TABLE bits DROP CONSTRAINT bits_current_version_id_fkey;

DROP TABLE bit_versions;
DROP TABLE bit_tags;
DROP TABLE tags;
DROP TABLE bits;
