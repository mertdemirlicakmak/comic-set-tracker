# Setlist — Product & Technical Spec

**Working name:** Setlist (rename later)
**Version:** 1.0
**Author:** Mert
**Status:** Milestone 3 (export) done; milestone 4 is a stage test — see `STATE.md`

> **Changes from 0.9:** Contract decisions made while implementing milestone 3,
> promoted out of `STATE.md` per §11 — see §13's "Added in 1.0". The export
> route's registered pattern, where the handler lives and why, how beat-sheet
> overflow is announced, and the `Content-Disposition` spelling. No direction
> changes; §4.5 and §6.3 are unchanged.
>
> **Changes from 0.8:** Contract decisions made while implementing milestones 1
> and 2, promoted out of `STATE.md` per §11 — see §13's "Added in 0.9".
> Timestamps, blank-after-trim rejection, optional-text NULLing, diff line
> counting, and the setlist rules the builder leans on (`UpdateSetlist` bumps
> `version`; `ReorderSetlist` accepts archived bits; `ListSetlists` carries
> items; all sums are server-side). No direction changes.
>
> **Changes from 0.7:** Contract decisions made while implementing milestone 1,
> promoted out of `STATE.md` per §11. New bits are created `draft` (§4.1);
> archival is a visibility flag and does not freeze a bit (§4.1); `ArchiveBit`
> is idempotent (§6.2); an unknown element of an input `tag_ids` list is
> `invalid_argument` (§6.2); `DiffBitVersions` error mapping pinned (§6.2);
> `CreateBitVersionResponse` embeds the updated `Bit` (§6.6); `ListBits`
> ordering, tag ordering, and empty-optional-text semantics pinned (§6.6);
> §6.1's error-code list gains `unauthenticated` and names the two
> error-detail shapes. No direction changes.
>
> **Changes from 0.6:** Contract decisions made while implementing milestone 0,
> promoted out of `STATE.md` per §11: civil dates ride the wire as
> `"YYYY-MM-DD"` strings validated calendar-exactly in-schema (§4.1); response
> embedding shapes and 1-based positions pinned (§6.6 new); `CreateBit` takes
> the initial body and creates version 1 (§6.2). No direction changes.
>
> **Changes from 0.5:** Consistency pass before implementation; no direction
> changes. `Setlist` gains the `version` column §6.4 was already checking
> against. `Show` gains optional `setlist_id` — the log flow's prefill (§7.2)
> referenced a show→setlist link the model didn't have. Bit archival defined
> as orthogonal to `status`. `LogShow` semantics pinned down: server derives
> `cut`, one log per show in v1. Browser-side auth mechanics, the serving
> model (the Go binary serves the SPA), and idempotency enforcement scope
> stated. Backups added to risks. Export path in §4.5 corrected to match §6.3.
>
> **Changes from 0.4:** API is defined in Protocol Buffers and served over
> Connect, not REST/OpenAPI. Matches the schema tooling used at work. `buf`
> breaking-change detection replaces Schemathesis as the contract-testing
> story. Real auth deferred to v1.5 to pay for the added scope. Rationale in
> §8.0.
>
> **Changes from 0.3:** Backend API layer moved from hand-written OpenAPI to
> generated. Superseded by 0.5.
>
> **Changes from 0.2:** All open questions resolved. `premise` added as an
> optional field on Bit. Tags become a first-class entity (freeform, with
> rename/merge). `audience_size_bucket` restored on Show. PDF export gains a
> beat-sheet mode.
>
> **Changes from 0.1:** Backend is Go, not Python. v1 re-cut around the taping:
> the library/builder half is the product, show logging is minimal, and the
> analytics layer is deferred to v2 pending evidence that logging actually
> happens. Added working-practice section.

---

## 1. Purpose

A personal system of record for stand-up material: what bits exist, how they've
evolved, how long they run, and which ones have been performed where.

The near-term forcing function is the special taping. The question the app has
to answer between now and then is **"do I have a real hour, and what is
actually in it?"** — which requires bits to be reusable objects with durations
rather than text in twenty separate documents.

The longer-term question — "which material is proven?" — needs performance
history, which needs a logging habit that may or may not survive. It is
therefore built minimally in v1 and expanded only if the habit sticks (§5).

Two things justify this over a notes app:

1. **Reuse without drift.** A bit is edited once; every setlist referencing it
   is current. No copy-paste divergence.
2. **Bits and shows are separate entities.** This is what eventually makes
   longitudinal questions answerable at all.

### 1.1 Secondary purpose (explicit)

This app is also the system under test for a separate E2E/API automation repo,
and a vehicle for learning Go. Feature selection is deliberately biased toward
things that are interesting to test — drag-and-drop, versioning with diffs,
file download, time math, responsive layouts. This is a stated design
constraint, not an accident.

It is a constraint, not the goal. An app that isn't used stops changing, and a
test suite that never faces a real change is worthless.

---

## 2. Non-goals

- **Not a capture tool.** Apple Notes stays the inbox for 2am premises. Setlist
  is the library and the record. If it tries to own capture it loses to Notes
  on speed and gets abandoned.
- **Not multi-user, not SaaS.** Single user, single tenant.
- **Not a writing environment.** Plain text / light markdown.
- **Not offline-first.** Online-only in v1 (accepted risk, §12).
- **Not an analytics product** — at least not until §5's gate is passed.
- **No audio/transcript ingestion.** Out of scope entirely.

---

## 3. Core user flows

### 3.1 Manage a bit
Create a bit with title, body, estimated duration, tags. Edit later; previous
versions retained and viewable as a diff.

### 3.2 Assemble a setlist
Pick bits, order by drag-and-drop, see running total against a target
("47 of 60 min"). Save as a named setlist. **This is the primary flow before
the taping.**

### 3.3 Take it on stage
Export a setlist as a print-ready PDF — large type, minimal, one line per bit.
Promoted into v1 because it is the point where the app touches an actual gig.

### 3.4 Log a show (minimal)
After a gig, on a phone: pick the setlist performed, tap an outcome per bit,
submit. **Must complete in under 60 seconds.** In v1 this only records data —
it does not yet drive any analysis. Whether it survives six weeks determines
whether §5's v2 analytics get built at all.

---

## 4. Domain model

### 4.1 Entities

**Bit**
- `id`, `title`, `premise` (nullable), `estimated_duration_sec`, `status`
  (`draft` | `active` | `retired`), `created_at`, `archived_at`
- Has many `BitVersion`; `current_version_id` points at the live one.
- Has many `Tag` via `BitTag`.
- **`premise` is optional and lives on Bit, not BitVersion.** It is the
  one-line "what is this actually about" — stable across rewrites, which is
  the point. If the premise changes, it is a different bit. Used as the
  subtitle in library list rows and as the line in beat-sheet exports (§4.5).
- **`archived_at` is orthogonal to `status`.** `ArchiveBit` stamps it; that
  hides the bit from the library and the builder's picker. `retired` is a
  statement about the material — no longer in rotation — and retired bits
  stay visible. An archived bit already on a setlist stays there and still
  counts toward its duration: silently dropping it would corrupt a saved set.
  The builder flags it instead.
- **A bit is created `draft`.** `CreateBitRequest` has no `status` field on
  purpose: the create form is for capturing material, not classifying it.
  Promotion to `active` or `retired` is an `UpdateBit`.
- **Archival hides a bit; it does not freeze it.** An archived bit is still
  readable (`GetBit`, `ListBitVersions`, `DiffBitVersions`) and still editable
  (`UpdateBit`, `CreateBitVersion`) — it is on setlists and may legitimately
  need a fix. v1 has no `UnarchiveBit`, so archiving is one-way until v1.5;
  the UI must confirm before calling it.

**Tag**
- `id`, `name` (unique, case-folded), `created_at`

**BitTag**
- `bit_id`, `tag_id` — composite PK

Tags are **freeform with autocomplete**, not a controlled vocabulary. The
taxonomy is not known up front and forcing one now would guess wrong. The
separate table (rather than a string array on Bit) exists so that rename and
merge are possible later — when "aile", "family", and "aile-ilişki" turn out to
be the same thing, they collapse in one operation instead of forty edits.

**BitVersion**
- `id`, `bit_id`, `version_number`, `body`, `note`, `created_at`
- Immutable once created. Editing a body creates a new version.

**Venue**
- `id`, `name`, `city`, `room_type` (`club` | `bar` | `theatre` | `open_mic` |
  `corporate` | `other`), `notes`

**Show**
- `id`, `venue_id`, `setlist_id` (nullable), `date`, `show_type` (`lineup` |
  `solo` | `open_mic` | `taping`), `slot_duration_sec`,
  `audience_size_bucket` (nullable), `notes`
- `setlist_id` is the planned setlist, attached at creation or any time
  before logging. It is what makes the log flow's prefill (§7.2) possible,
  and it preserves the plan even if logging never happens. Same argument as
  `bit_version_id`: cheap to record now, impossible to reconstruct later. If
  `LogShowRequest` names a different setlist — plans changed in the parking
  lot — the override is saved back.
- `date` is a civil date (`YYYY-MM-DD`), not a timestamp. Shows happen at
  night; a UTC timestamp would file a 23:30 gig under tomorrow. On the wire it
  is a `string` (not `google.type.Date` — no googleapis dep, and the flat
  string sorts naturally over the JSON transport), validated calendar-exactly
  in-schema via protovalidate, so `2026-02-30` fails as `invalid_argument`
  rather than at the Postgres `DATE` column.
- `audience_size_bucket` ∈ `under_20` | `20_50` | `50_100` | `100_250` |
  `over_250`
- Buckets, not a number. You will not count the room, and a fabricated precise
  figure is worse than an honest range. Optional and never blocking — it is
  recorded at show creation, not during the 60-second log flow.
- Its value is as an interpretive filter later: a bit that dies in a 15-person
  bar and kills in a 200-seat theatre has not been inconsistent, it has been
  mis-roomed. Without this field that distinction is invisible.

**Setlist**
- `id`, `name`, `target_duration_sec`, `version`, `created_at`, `is_template`
- Has many `SetlistItem`.
- `version` increments on every mutation; it is the value `expected_version`
  (§6.4) checks against. 0.5 relied on it without giving it a column.
- `is_template` means exactly one thing: excluded from the log flow's prefill
  (§7.2) and grouped separately in the setlist list. No other behavior
  attaches to it.
- A bit appears at most once per setlist — `invalid_argument` on duplicates.
  A callback is a delivery technique, not a second row.

**SetlistItem**
- `id`, `setlist_id`, `bit_id`, `position`, `note`

**Performance**
- `id`, `show_id`, `bit_id`, `bit_version_id`, `position`, `outcome`,
  `actual_duration_sec` (nullable), `note`
- One row per bit performed at one show. The fact table.
- `bit_version_id` is snapshotted server-side at log time. Cheap to record now,
  impossible to reconstruct later — this is why logging stays in v1 even with
  the analytics deferred.

### 4.2 Outcome scale

Fixed four-point scale, chosen for tap speed:

| Value | Label |
|---|---|
| `killed` | Better than expected |
| `worked` | Did what it should |
| `soft` | Landed weakly |
| `died` | Failed |

Plus `cut` — on the setlist, not performed. Recorded as a `Performance` row so
plan-vs-actual is preserved. Cut rows are derived server-side from the
setlist (§6.5); the client never sends them.

No numeric scale. Numeric scales invite deliberation; deliberation kills the
60-second target.

### 4.3 Runtime math (v1)

- Setlist estimated duration = sum of member bits' estimates.
- Show actual duration = sum of recorded actuals.
- If actuals exist, **suggest** updating a bit's estimate toward the observed
  mean. Never auto-apply.
- All of this is computed server-side and returned on the wire. The frontend
  renders sums; it never produces them. One implementation, one set of tests.

### 4.4 Derived metrics — **deferred to v2, gated**

Reliability scoring, staleness, untested-ness, version-delta ("did the rewrite
help?").

Deliberately not in v1. At 4–8 sets a month across wildly varying rooms, a
single bit needs six months to a year to accumulate enough post-rewrite
performances to say anything that isn't noise. Building a scoring engine before
the data exists produces a table of anecdotes. Build it when there is a year of
logs, not before.

### 4.5 Export modes

Export is the plain-HTTP endpoint `GET /export/setlist/{id}.pdf?mode=full|beats`
(§6.3). Two modes:

**`full`** — every bit's title, premise, and body. For rehearsal, review, and
sending yourself something to read on a plane.

**`beats`** — the beat sheet. Title and premise only, one line per bit, large
type, high contrast, no body text. This is the stage artifact: something
glanceable on a stool or taped to a monitor under bad lighting. It is what
makes the app useful during a set rather than only before one.

Beat sheet constraints: minimum 18pt, single column, numbered, fits one page
for sets up to ~20 bits. If it needs a second page it has failed at its job —
warn rather than paginate silently.

---

## 5. Scope

### v1 — the taping-useful half
- Auth: single bearer token from env var (real JWT deferred — §8.3)
- Bit CRUD, tagging, versioning with diff view
- Setlist assembly, drag-and-drop ordering, running duration vs. target
- **PDF export of a setlist** (promoted from v1.5)
- Venue CRUD (minimal)
- Show creation + minimal mobile log flow
- Deployed to homelab, reachable from phone

### v1.5
- Real auth: JWT with refresh rotation
- Actual-duration capture per bit
- Bulk tag operations
- Search across bit bodies
- Bit detail: raw performance history list (no scoring, just the record)
- Correct a logged show: relog replaces the show's performances (v1 refuses a
  second `LogShow` outright — §6.5)
- `UnarchiveBit`, alongside the tag management screen — v1 archival is
  one-way (§4.1, decision 30)

### v2 — **gated on the logging habit surviving 6 weeks**
- Derived metrics (§4.4) and library sort/filter by them
- Hour-builder: assemble a long set, warn on untested bits
- Setlist comparison view
- Calendar view of shows

### Explicitly out
Collaboration, sharing, native mobile, offline sync, file attachments,
background job processing, AI anything.

> Attachments and async job processing were in 0.1 partly because they were a
> good test surface. That is not a good enough reason. Cut.

---

## 6. API design

**Protocol Buffers over Connect.** Services and messages are defined in `.proto`
files; the Go server and the TypeScript client are both generated from them.
Connect servers speak Connect, gRPC, and gRPC-Web over the same endpoint, and
accept plain HTTP/JSON — so `curl`, Python `requests`, and browser `fetch` all
work with no Envoy or grpc-web proxy in front.

This is RPC, not REST. There are no resources, no `PATCH`, no ETags, and no
RFC 9457 problem+json. The §6.4 and §6.5 semantics survive the translation
unchanged — they were always more natural as RPC than as REST.

### 6.1 Conventions

- One proto package: `setlist.v1`. Directory `proto/setlist/v1/`.
- IDs are UUIDv7, carried as `string`.
- Timestamps are `google.protobuf.Timestamp`.
- Optional scalars use `optional` (explicit presence), not sentinel values.
- Enums are prefixed and start at `_UNSPECIFIED = 0`, per Buf lint defaults.
- Errors are Connect codes (`invalid_argument`, `not_found`,
  `failed_precondition`, `already_exists`, `unauthenticated`) carrying error
  details. Two detail shapes exist and both carry the same field-path form:
  **schema** violations carry `buf.validate.Violations` (emitted by the
  protovalidate interceptor before any handler runs); **semantic** violations
  carry `setlist.v1.ErrorDetail`. Clients that want a field path must read
  both.
- Validation rules are declared in the proto via **protovalidate**, not written
  by hand in handlers.
- Pagination follows the AIP-158 shape: `page_size` / `page_token` in the
  request, `next_page_token` in the response. Default `page_size` 50, capped
  at 200.
- Mutating RPCs take an `idempotency_key` field. In v1 the server *enforces*
  it only on `LogShow` — the one RPC sitting behind a retry queue. Elsewhere
  the field exists in the schema so honoring it later is a server change, not
  a schema change.
- Every RPC takes a dedicated `XRequest` and returns a dedicated `XResponse`
  message — never a bare entity, never `google.protobuf.Empty`. This is what
  makes adding a field later a non-breaking change.

### 6.2 Services

```protobuf
service BitService {
  rpc CreateBit(...)        returns (...);
  rpc GetBit(...)           returns (...);
  rpc ListBits(...)         returns (...);   // filter: status, tag_ids
  rpc UpdateBit(...)        returns (...);   // metadata + tags — not body
  rpc ArchiveBit(...)       returns (...);   // soft delete
  rpc CreateBitVersion(...) returns (...);   // body change → new version
  rpc ListBitVersions(...)  returns (...);
  rpc DiffBitVersions(...)  returns (...);   // from, to — server-computed
  rpc ListBitPerformances(...) returns (...); // v1.5 — raw record, no scoring
}

service SetlistService {
  rpc CreateSetlist(...)    returns (...);
  rpc GetSetlist(...)       returns (...);
  rpc ListSetlists(...)     returns (...);
  rpc UpdateSetlist(...)    returns (...);   // name/target/template — not items
  rpc DeleteSetlist(...)    returns (...);
  rpc ReorderSetlist(...)   returns (...);   // full ordered replace — §6.4
  rpc DuplicateSetlist(...) returns (...);
}

service TagService {
  rpc ListTags(...)   returns (...);   // query prefix for autocomplete
  rpc CreateTag(...)  returns (...);
  rpc RenameTag(...)  returns (...);
  rpc MergeTags(...)  returns (...);   // reassigns, deletes source
  rpc DeleteTag(...)  returns (...);   // failed_precondition if in use
}

service VenueService {
  rpc CreateVenue(...) returns (...);
  rpc ListVenues(...)  returns (...);
  rpc UpdateVenue(...) returns (...);
}

service ShowService {
  rpc CreateShow(...) returns (...);
  rpc GetShow(...)    returns (...);
  rpc ListShows(...)  returns (...);   // filter: date range, venue
  rpc UpdateShow(...) returns (...);
  rpc DeleteShow(...) returns (...);   // unlogged shows only
  rpc LogShow(...)    returns (...);   // §6.5
}
```

Three notes on the surface above:

- **Bit↔tag assignment has no RPCs of its own.** `CreateBit` and `UpdateBit`
  take the complete `tag_ids` list, replace semantics — same shape as §6.4.
  Tags are created explicitly via `CreateTag` first; the API never conjures
  tags from strings as a side effect.
- **Setlist membership changes go through `ReorderSetlist`.** Adding and
  removing a bit are the same operation as reordering: send the full list.
  `UpdateSetlist` touches only name, target, and the template flag.
- **`DiffBitVersions` returns a server-computed line diff.** The frontend
  renders the hunks it is given. A diff is a pure function — unit-testable on
  the server, a rendering behavior everywhere else.
- **`CreateBit` takes the initial `body` and creates `BitVersion` 1**, so
  §3.1's create-with-body flow is one RPC, not two.
- **`ArchiveBit` is idempotent.** A second call returns the bit with its
  *original* `archived_at`, not a fresh stamp and not `failed_precondition`:
  `idempotency_key` is unenforced in v1, so a retried archive must be safe,
  and re-stamping silently rewrites the archival date.
- **An unknown element of an input `tag_ids` list is `invalid_argument`**,
  with `ErrorDetail.field` naming the offending index (`tag_ids[2]`).
  `not_found` is reserved for the RPC's addressed resource. A `tag_id` in
  `ListBits`' *filter* that does not exist is likewise `invalid_argument` — a
  typo returning an empty page is a bad debugging surface.
- **`DiffBitVersions` error mapping.** Unknown `bit_id` → `not_found`
  (`bit_id`). A version id that exists nowhere → `not_found`
  (`from_version_id`, checked before `to_version_id`). A version that exists
  but belongs to another bit → `invalid_argument` on the same field.
  `from_version_id == to_version_id` is legal and returns zero hunks — the
  version picker transits through it on first paint. Direction is
  unconstrained: a reversed pair returns a reversed diff.

### 6.3 What is *not* Connect

**PDF export is a plain `net/http` handler**, mounted alongside the Connect
services: `GET /export/setlist/{id}.pdf?mode=full|beats`. Binary download over
RPC is awkward and buys nothing. Accepted asymmetry — the server runs both a
Connect mux and a small conventional handler.

`/healthz` and `/readyz` are likewise plain HTTP, so Kubernetes probes and CI
wait loops need no special client.

### 6.4 Reordering

`ReorderSetlist` takes the **complete ordered list** of `{bit_id, note}` and
replaces the collection. Not per-item position updates.

Idempotent, atomic, immune to partial-update races, and makes the drag-and-drop
assertion a single clean call. The REST version of this used `If-Match` against
an ETag for optimistic concurrency; the RPC version carries an explicit
`expected_version` int on the setlist instead, and returns `failed_precondition`
on mismatch.

### 6.5 Show logging

One atomic RPC:

```protobuf
message LogShowRequest {
  string show_id = 1;
  string setlist_id = 2;
  repeated LogEntry entries = 3;
  optional string notes = 4;
  string idempotency_key = 5;
}

message LogEntry {
  string bit_id = 1;
  Outcome outcome = 2;
  optional int32 actual_duration_sec = 3;
}
```

Version snapshotting happens server-side — the client never sends
`bit_version_id`. Keeps the mobile client dumb and prevents a stale client from
attributing a performance to the wrong version.

Semantics, pinned down:

- **`LogEntry.outcome` rejects `cut` in-schema** — cut is derived, never sent
  (§4.2), and the proto enforces it.

- **`entries` lists performed bits only**, in setlist order. Setlist members
  absent from `entries` are recorded as `cut` — derived server-side, never
  sent. In the UI this falls out of §7.2: an untapped row submits as cut.
- **Off-setlist bits are accepted** — material gets inserted on the fly. They
  take positions after the setlist's, in entry order.
- **`position` is the setlist position** (cut rows included). Mid-show
  reordering is not capturable in a 60-second flow and is not attempted.
- **One log per show.** A second `LogShow` for the same `show_id` returns
  `failed_precondition`; a retry with the same `idempotency_key` is, of
  course, idempotent. Correcting a mis-tap is v1.5's relog-replaces flow
  (§5), not a v1 edit surface.
- **`DeleteShow` refuses a logged show** with `failed_precondition`. An
  unlogged show is a plan and a plan can be wrong — a mistyped date, a booking
  that fell through — so it deletes outright. Once the log exists the show is
  the record of a night, and v1 has no way to write that record again.

### 6.6 Response shapes

Pinned during milestone 0 so the frontend stays a renderer (§4.3):

- `GetBitResponse` embeds the current `BitVersion`, not just its id.
- `SetlistItem` embeds its `Bit`, server-populated.
- `Setlist` carries server-computed `estimated_duration_sec` on the wire.
- `LogShowResponse` returns the show plus **all** `Performance` rows,
  derived cuts included — the client sees exactly what was recorded.
- `GetShowResponse` returns the same log back, plus the `Bit` each row names,
  and is empty on both counts until the show is logged. A record that can only
  be read in the response to the write that made it is indistinguishable from
  one that was never written.
- `Show.logged` is on the wire, so `ListShows` can say which nights are
  written down without a call per row.
- Positions are 1-based everywhere. `Setlist.version` starts at 1.
- `idempotency_key` is schema-required (`min_len 1`) only on `LogShow`,
  matching §6.1's enforcement scope; elsewhere it may be empty.
- `CreateBitVersionResponse` embeds the updated `Bit` alongside the new
  `BitVersion`, so the detail screen needs no follow-up `GetBit` after
  `current_version_id` moves.
- `ListBits` returns **most recently inserted first: descending `id`**. Ids
  are UUIDv7, so this is wall-clock insertion order — which is *not*
  `created_at` order when `x-test-now` is in play, because `created_at` comes
  from the injected clock. `page_token` is an opaque base64url cursor over the
  same key; it is not a number and carries no filter state.
- Tag lists are ordered case-folded by name (`lower(name)` ascending)
  everywhere: `Bit.tags` and `ListTagsResponse.tags`.
- An `optional` text field that arrives present-but-empty is stored as SQL
  NULL and comes back **unset**, never as a present empty string. This is the
  same rule for `Bit.premise` (whose empty string is documented as "clears the
  premise") and `BitVersion.note`, on create and on update alike.

---

## 7. UI

### 7.1 Screens

| Screen | Version | Notes |
|---|---|---|
| Library (bit list) | v1 | Premise as row subtitle; filter by tag/status; **no metric sorting until v2** |
| Bit detail | v1 | Title, premise, body, versions, diff, tags |
| Setlist builder | v1 | Two-pane, drag-and-drop, running duration |
| Setlist export | v1 | Both modes (§4.5); beat sheet is the stage artifact |
| Show log (mobile) | v1 | 60-second constraint |
| Shows list | v1 | Reverse chronological |
| Venues | v1 | Minimal CRUD |
| Tag management | v1.5 | Rename, merge, orphan cleanup |

### 7.2 Show log requirements

- ≤2 taps from app root.
- Prefills today's show and its attached setlist (§4.1); falls back to the
  last-used setlist.
- One row per bit, four outcome buttons, thumb-reachable.
- An untapped row submits as `cut` (§6.5), styled so it reads as a decision,
  not an omission. No fifth button; cutting is the absence of a tap.
- No required free-text.
- Optimistic submit; queue and retry on failure.
- **Acceptance test: 8-bit set logged in under 60 seconds, one-handed.**

### 7.3 Design notes

Dense over airy — a tool, not a marketing page. Builder works at 1280px+; log
flow works at 375px. Dark mode from the start; it will be used in dark rooms.

**Density stops at the text controls on phones.** Every input, textarea and
select is 16px below the `sm` breakpoint and reverts to the dense size above
it. Under 16px iOS Safari zooms the page on focus, which pushes the field's
right edge off-screen and makes the caret unfollowable while typing — the
form becomes unusable on the device the log flow exists for. This is a floor,
not a preference: it is not a type scale to be tidied into one size.

Frontend stays deliberately dumb (§8 rationale): generated API client, server
state in TanStack Query, minimal local state, no clever abstractions.

---

## 8. Technical stack

**Schema & API**
- Protocol Buffers (proto3), `proto/setlist/v1/`
- **`buf`** — lint, format, breaking-change detection, managed codegen
- **Connect** (connectrpc.com) — Go server + TypeScript client from the same protos
- **protovalidate** — validation rules declared in the proto

**Backend — Go**
- Go 1.22+
- PostgreSQL 16
- `sqlc` — type-safe Go from raw SQL
- `goose` — migrations
- `testcontainers-go` for backend integration tests
- PDF generation: `gopdf` or `maroto`
- Auth: bearer token from env var in v1; real JWT with refresh rotation at v1.5

**Frontend**
- React 18 + TypeScript, Vite
- `@connectrpc/connect-web` + generated TS client
- TanStack Query
- `dnd-kit` for drag-and-drop
- Tailwind CSS

**Infrastructure**
- Docker, multi-stage; static binary into distroless (~15MB image)
- **The Go binary embeds the built SPA** (`embed.FS`) and serves it alongside
  the API. One process, one container, one origin — CORS never enters the
  picture. In dev, Vite proxies API calls to the Go server.
- docker-compose for local dev
- Homelab Kubernetes for deployment
- GitHub Actions CI
- **Nightly `pg_dump` shipped off-box.** The database is the only copy of the
  material; losing it loses the record. A backup that has never been restored
  is a hope, not a backup — one restore drill before milestone 6.

### 8.0 Why proto + Connect

Reversed from 0.4's Huma/OpenAPI plan. The deciding reason is external to the
project: **the services under test at work define their API models in proto.**
Reading those definitions fluently, and understanding the Go they generate, is a
direct capability upgrade in the day job. No other schema choice does that.

Secondary reasons:

- **`buf breaking` in CI is a better contract story than schema fuzzing.**
  Failing a build on a backward-incompatible API change is a thing most SDET
  portfolios do not contain, and it is closer to what platform teams actually
  care about.
- **Single source of truth, enforced by codegen.** Same property the Huma plan
  had, by a different route.
- **Validation lives in the schema** via protovalidate, not scattered in handlers.
- **Testing Connect/gRPC is uncommon in SDET work.** It differentiates.

Connect specifically, rather than plain gRPC: it serves HTTP/JSON on the same
endpoint, so the API stays inspectable with `curl` and callable from Python
`requests` without a proxy. If work uses plain gRPC, the proto and codegen
skills transfer wholly — only the transport differs, and Connect can serve
gRPC too.

### 8.1 What this costs

Stated plainly, because these are real:

- **Schemathesis is out.** There is no OpenAPI document to fuzz. `buf breaking`
  replaces it as the contract mechanism (§9). Property-based API fuzzing can be
  reintroduced later against the JSON transport if it turns out to be missed.
- **REST idioms are gone** — `PATCH`, ETags, `problem+json`, resource URLs.
  Some of that is genuinely useful vocabulary in interviews. Offset by the
  plain-HTTP export handler (§6.3), which keeps a small conventional surface.
- **Two servers in one process** — Connect mux plus plain handlers.
- **A fourth new technology** on top of Go, React, and TypeScript.

### 8.2 Why Go

1. **It is the platform-engineering language** — Kubernetes, Docker, Terraform,
   Prometheus, etcd. The DevOps/Platform transition is the point.
2. **It pays off at work immediately.** The services under test are Go, defined
   in proto. Reading them turns black-box testing into something better, and
   there are colleagues to ask.
3. **A CRUD service is Go's sweet spot.** No generics gymnastics, no heavy
   concurrency, no lifetime puzzles. Productive in ~2 weeks.

Python is not being traded away — the test repo (§9) stays pytest and Playwright.

### 8.3 Paying for the added scope

Proto + Connect + buf is a fourth new thing on evenings that already contain a
taping and a job search. To keep v1 the same size, **real auth moves to v1.5**:
v1 authenticates with a single bearer token read from an env var. Auth is a
good test surface, but it is a well-understood one that can be added at any
time — the schema tooling is the thing worth learning now.

Browser mechanics, since a bearer token has to reach an SPA somehow: first
visit shows a token prompt; the token lives in `localStorage` and a client
interceptor attaches `Authorization: Bearer` to every call. The PDF export is
fetched with the header and saved via a blob URL — never a bare `<a href>`,
because a navigation cannot carry the header. This is a homelab app for one
person; the token gates the door and TLS at the ingress does the rest.

**What the token gates, precisely.** Everything that carries material: every
`setlist.v1` and `setlist.test.v1` service, and `/export`, whatever the
method. Served without a token: `/healthz`, `/readyz`, and **plain `GET`/`HEAD`
of the SPA bundle and its assets** — necessarily, because the screen that asks
for the token ships inside that bundle. Gating it means a cold browser gets a
raw 401 with no way to recover and every deep link is a dead end, which is
what confined the app to the Vite dev server before milestone 6. The bundle is
static JavaScript and contains no material. The gated list is built from the
generated service names, so renaming a service in the proto moves it or breaks
the build rather than silently unguarding it.

---

## 9. Testability requirements

Product requirements, not test-repo concerns. The app ships with these.

- **Protos are the contract, and CI enforces it.** `buf lint`, `buf format
  --diff`, and generated-code drift check (regenerate, fail on uncommitted
  diff) on every PR.
- **`buf breaking` against the main branch.** A backward-incompatible schema
  change fails the build. This is the headline contract-testing mechanism and
  replaces Schemathesis.
- **JSON transport stays enabled in all environments.** The Python test repo
  calls the API over plain HTTP/JSON rather than through a generated gRPC
  client, which keeps the API inspectable and the test repo's dependencies
  light.
- **`data-testid` on every interactive element.** Convention:
  `{screen}-{element}-{identifier}`, e.g. `setlist-item-drag-handle-3`.
  Enforced by lint rule.
- **Seed and reset RPCs behind a flag.** A `TestService` with `Seed` (takes a
  fixture name, returns created IDs) and `Reset` (truncate + re-migrate),
  registered on the mux only when `APP_ENV=test`. Kept in a separate
  `setlist.test.v1` proto package so it is obvious it is not part of the
  product API and is excluded from `buf breaking` checks.
- **Deterministic clock.** An `x-test-now` request header overrides `now()`
  when `APP_ENV=test` — Connect passes headers through, so this works
  identically over JSON and gRPC transports.
  Build this at milestone 0 — retrofitting a clock abstraction into existing
  query code is miserable, and anything date-sensitive is untestable without it.
- **`/healthz` and `/readyz`.** CI waits on `/readyz` before running tests.
- **Structured JSON logs** with a request ID echoed in response headers, so a
  failing test traces to a server-side line. Emitted from a Connect
  interceptor, not per-handler.
- **Published container images tagged by commit SHA.** The test repo pulls a
  tag; it never builds the app.

The E2E/API repo is separate and consumes a published image. Two repos, not a
monorepo — it forces real versioning and environment provisioning.

---

## 10. Milestones

| # | Deliverable | Done when |
|---|---|---|
| 0 | Skeleton | Protos defined, `buf generate` wired, Go + Postgres + React in compose, `/healthz` green, CI runs lint + breaking + drift check on PR, **deterministic clock in place** |
| 1 | Bits | CRUD + versioning + diff |
| 2 | Setlists | Builder with drag-and-drop, duration math |
| 3 | Export | Print-ready PDF of a setlist |
| 4 | **Use it** | One setlist built in the app and taken on stage |
| 5 | Shows | Show CRUD + minimal mobile log flow |
| 6 | Deploy | Running in homelab, reachable from phone |
| 7 | **Log it** | One real gig logged on a phone, post-show, in the wild |
| 8 | Test repo | Separate repo, API (JSON transport) + UI suites green against a published tag |

**Milestone 4 is the first real gate.** If the builder isn't good enough to
replace whatever you do now, fix that before writing the logging half.

**Milestone 7 gates v2 entirely.** Six weeks of actual logging, or the
analytics layer never gets built. That is an acceptable outcome — the app is
still useful and the test repo still has everything it needs.

---

## 11. Working practice (Claude Code)

Three files, kept separate. Conflating them is why trackers rot.

**`CLAUDE.md` — durable conventions.** Auto-loaded every session. Stack,
commands for test/lint/migrate/`buf generate`, `data-testid` format, "reorder
is a full-collection replace", "protos are the source of truth — never
hand-edit anything under `gen/`, change the `.proto` and regenerate", "new
fields are added, never renumbered or reused".

That last one matters more than it looks: an assistant that renumbers a proto
field to tidy things up has silently broken wire compatibility, and `buf
breaking` is the only thing that will catch it.

Include the instruction: *at the end of any task that changes state, update
`STATE.md`.*

**`setlist-spec.md` — this document. The contract.** When a decision changes, edit the
spec. Do not record the change elsewhere; two sources drift and then neither is
trusted.

**`STATE.md` — current position.** ~40 lines, rewritten constantly:
- Current milestone and its done-condition
- What is mid-flight right now
- Known-broken things and deferred TODOs
- Decisions made during implementation that extend or contradict the spec

**Not** a log of completed work — that is `git log`, and it is better than
anything hand-maintained. A tracker that accumulates a changelog becomes a file
nobody reads and every session pays tokens to load.

Commit all three. `STATE.md` earns its keep only across sessions — it is what
prevents twenty minutes of archaeology after a two-week gap for taping prep.

---

## 12. Risks

| Risk | Severity | Mitigation |
|---|---|---|
| Four new things at once (Go + React + TS + proto/buf) | **High** | Frontend stays dumb; real auth deferred to v1.5 to keep v1 the same size |
| Connect/proto tooling rabbit hole | Medium | `buf` handles codegen; if a day goes to plugin config, fall back to REST and keep the protos as documentation |
| Scope creep starves taping prep | **High** | v1 frozen; anything new goes to v2; milestone 4 is early on purpose |
| Logging habit doesn't stick | Medium | Downgraded from Critical — analytics deferred, so the app survives this outcome |
| Show volume too low for meaningful stats | Medium | §4.4 deferred until a year of data exists |
| Online-only fails backstage on bad signal | Medium | Optimistic submit + retry queue |
| Homelab data loss — the record is irreplaceable | **High** | Nightly off-box `pg_dump`; restore drill before milestone 6 |
| Built for the test repo, not for use | Medium | Attachments/async jobs cut; milestone 4 gate |
| Versioning UX is fiddly | Low | Auto-version on save with optional note; no manual commit step |

---

## 13. Decisions made in this draft

Overrule any of these:

1. **Go backend.** Platform-engineering alignment, work relevance, good fit.
2. **Protos over Connect**, generating both Go server and TS client. Chosen
   because work defines API models in proto — see §8.0. Reversed from 0.4.
3. **`buf breaking` in CI is the contract mechanism**, replacing Schemathesis.
4. **Analytics deferred to v2 and gated** on the logging habit surviving.
5. **PDF export promoted to v1** — it is where the app touches a real gig.
6. **Attachments and async jobs cut entirely.** Test surface is not sufficient
   justification for scope.
7. **Four-point outcome scale, not numeric.** Speed over granularity.
8. **`cut` recorded as a performance row.** Preserves plan-vs-actual.
9. **Versions auto-created on body edit**, not manually committed.
10. **Reorder is a full-collection replace**, with `expected_version` for
    optimistic concurrency.
11. **Show logging is one atomic RPC.**
12. **v1 auth is a bearer token from an env var.** Real JWT with refresh
    rotation moves to v1.5, paying for the proto/Connect scope (§8.3).
13. **Venue is a first-class entity**, not a string on Show.
14. **SPA, not server-rendered.** Hard API boundary, better test surface.
15. **PDF export and health endpoints stay plain HTTP**, not RPC.
16. **`premise` is optional and lives on Bit**, stable across versions.
17. **Tags are freeform but a real entity**, so rename/merge stay possible.
18. **Audience size is bucketed and optional**, captured at show creation.
19. **Export has two modes**, `full` and `beats`.

### Added in 0.6

20. **`Setlist.version` is a real column**, incremented on every mutation —
    §6.4's `expected_version` finally has something to check against.
21. **`Show.setlist_id`, optional, attached before logging.** A `LogShow`
    naming a different setlist saves the override back.
22. **Cut is derived server-side.** The client sends performed bits only;
    untapped rows in the log UI submit as cut.
23. **One `LogShow` per show in v1.** Corrections are a v1.5 relog-replaces
    flow.
24. **Archival is orthogonal to status.** Archived bits vanish from library
    and picker but stay on setlists, flagged, still counting toward duration.
25. **Bit tagging is a full-replace `tag_ids` list** on create/update; no
    implicit tag creation from strings.
26. **The Go binary embeds and serves the SPA.** One origin; no CORS, and the
    PDF download stays same-origin.
27. **Idempotency is enforced only on `LogShow` in v1.** The field exists on
    every mutation so enforcing it later is not a schema change.
28. **`Show.date` is a civil date**, not a timestamp. Late shows belong to the
    day they happened.
29. **Nightly off-box backups, restore drill before deploy.** The database is
    the only copy of the material.

### Added in 0.8

30. **Archival is one-way in v1.** No `UnarchiveBit` — the RPC list in §6.2 is
    frozen, and a restore view would need the RPC *and* a way to list only
    archived bits (`include_archived` widens to *all* bits, it does not
    narrow). Mitigated by a two-step confirm that says so. Moves to v1.5.
31. **`page_token` carries no filter state.** Changing `status` / `tag_ids` /
    `include_archived` mid-pagination resumes the keyset past the cursor under
    the new filter — well-defined, if surprising. Binding the filter set in is
    complexity a single-user app does not need; the token's `/1` kind suffix
    is the upgrade path if milestone 8 ever wants `invalid_argument` here.
32. **A reversed diff is legal.** "What did the rewrite change?" and "undo
    preview" are one RPC with swapped arguments; rejecting the reversed pair
    would take a CEL rule on the request, not a handler check.

### Added in 0.9 — settled while building milestones 1 and 2

33. **`uuid.NewV7()` reads the wall clock, not `internal/clock`.** Second
    sanctioned exception alongside the logging middleware's duration
    measurement: an identifier is not domain time, and ids derived from a
    frozen `x-test-now` would tie and collapse the keyset ordering every list
    depends on. Corollary: never assert list order against `created_at`
    values a test set.
34. **Blank-after-trimming is rejected by handlers.** protovalidate's
    `min_len 1` passes `"   "`, which would otherwise be stored and returned
    in violation of the same rule on the response. Applies to bit titles, tag
    names and setlist names.
35. **Optional text that trims to empty is stored NULL** — `premise`, a
    version `note`, a setlist item's note. It comes back unset rather than
    present-but-empty, so the two spellings of "no text" are one value.
36. **Diff line counting: one trailing newline terminates the last line**
    rather than starting an empty one, and `""` is zero lines. Bodies
    differing only by a trailing newline therefore diff as identical —
    `DiffLine` has no "\ No newline" marker, so the difference is not
    expressible on the wire. Context is fixed at 3 lines.
37. **All sums are computed server-side and rendered, never recomputed by the
    frontend** (§4.3 made concrete). A setlist's `estimated_duration_sec` is
    derived from the items already loaded, so the wire total can never
    disagree with the rows printed under it — and the builder's meter lags a
    save rather than showing a number the server has not blessed.
38. **`ListSetlists` populates `items` on list rows.** setlist.proto permits
    omitting them, but `Setlist` carries no item-count field, so omitting
    them would leave the list screen unable to say how big a set is. One
    batch query per page; not an N+1.
39. **`UpdateSetlist` bumps `version` too.** A rename landing between a
    client's `GetSetlist` and its `ReorderSetlist` correctly invalidates the
    reorder: name and items are one optimistic-concurrency unit, not two.
40. **`ReorderSetlist` accepts archived bits.** It must — the call is a full
    replace, so rejecting them would make the first drag on a set containing
    an archived bit impossible to save. The picker is where archived bits are
    hidden (decision 24); the wire is not.
41. **Response validation runs client-side in the test harness only.**
    Turning it on in the server would make the environment the E2E repo
    drives behave differently from the shipped image.

### Added in milestones 5–6

42. **`LogShow`'s idempotency key has a non-UUID fallback.** The field is
    `min_len 1` in schema and it is the one key the retry queue replays, but
    `crypto.randomUUID` is secure-context-only and the homelab is reached over
    plain HTTP. A timestamp-plus-noise string fills in, because an empty key
    would turn every replay into a second log.
43. **The log retry queue splits errors into terminal and weather.**
    `invalid_argument`, `not_found`, `already_exists`, `failed_precondition`,
    `permission_denied`, `unauthenticated` and `unimplemented` are held as a
    visible rejection with retry/discard — never silently dropped, never
    hammered. Everything else retries on load, on `online`, and on a 30s
    heartbeat. A set's record is not something to lose quietly.
44. **Outcomes may not borrow the reserved colour pairs.** `ok`/`alarm` is
    system state and `add`/`del` is content change (§7.3's palette contract).
    A bit dying on stage is data, not a fault, so `killed`/`worked`/`soft` run
    on tungsten and fog, and `died` takes the palette's one cold hue.
45. **The app deploys as a single replica with `Recreate`.** The server runs
    its migrations at startup, so two pods coming up together would race, and
    a rolling update would migrate the schema under the version still serving.
    Scaling this app was never the point; not corrupting it is.
42. **Integration tests carry no build tag.** `make test` and CI both run
    them; `SETLIST_NO_DOCKER=1` skips locally and is refused when `CI` is set.

### Added in 1.0 — settled while building milestone 3

43. **The export route is registered as `GET /export/setlist/{file}`.** A
    `ServeMux` wildcard must be a whole path segment, so `"{id}.pdf"` is not a
    pattern — it panics at registration. The served URL is still §6.3's
    `/export/setlist/{id}.pdf`; the handler splits the extension itself.
    **Nothing under `/export/` may fall through to the SPA** — the whole
    namespace 404s instead. The fallback answers `index.html` with a 200 for
    any GET path the mux does not know, and a browser saves that as a `.pdf`
    that will not open, so a version-skewed client or a mistyped URL reads as
    "the export is broken" rather than "the wiring is wrong". The client
    checks the response `Content-Type` for the same reason: a 200 is not on
    its own evidence of a PDF.
44. **The export handler lives in `internal/rpc`, beside the Connect
    services, not in `internal/server` with the other plain-HTTP handlers.**
    Decision 37 puts every sum server-side, and `estimated_duration_sec` is
    summed in the row→proto conversion — so the handler builds the same
    `Setlist` message the builder renders and flattens that. A second load
    path next to the health probes would be one refactor away from printing a
    total the app never showed. `internal/export` itself stays free of protos,
    HTTP and the database, which is what makes the layout testable.
45. **Beat-sheet overflow is announced twice**: a banner at the foot of page 1
    and an `x-setlist-export-overflow: true` response header. §4.5 requires a
    warning rather than silent pagination but does not say where; the header
    is what lets the app warn before the file has been opened. Overflow is a
    beat-sheet verdict only — the full document is meant to run long.
46. **`Content-Disposition` carries both `filename=` and `filename*=`.** The
    material is Turkish and the bare parameter is ASCII-only, so without the
    RFC 8187 form "Açılış Seti" saves as "A-l-Seti". A name with no ASCII at
    all falls back to `setlist-{mode}.pdf`.
47. **The browser downloads the PDF with `fetch` into a blob, not a link.**
    Auth is a bearer header (§8.3) and an `<a href>` cannot carry one. The
    filename comes from the response header rather than being rebuilt in the
    client, so the server stays the only thing that names the file.
48. **A bit whose `current_version_id` is unset exports with an empty body**
    rather than failing the request. The column is nullable only because the
    bit row is inserted before its first version, so this is unreachable —
    but a printout missing one body beats a 500 twenty minutes before a set.

### Added after the first week of real use

49. **`DeleteShow` exists, and stops at the log** (§6.5). The original rule
    was that a show is the durable record and there is no delete at all; a
    week of use found the hole that leaves — a show mistyped in the afternoon
    stays on the books forever, and the books are what the log flow reads. The
    line moved to where the record actually starts: the log.
50. **`Show.logged` is a bool, not a `logged_at` timestamp.** Nothing records
    *when* a log was written — `LogShow` stamps only the key that wrote it —
    and a timestamp backfilled from the show's date would be fiction on the
    one screen whose whole job is to be the record. A real `logged_at` is
    additive later if the question ever gets asked.
51. **Durations accept `.` and `,` as well as `:`.** The phone's number pad
    has no colon: `inputMode="numeric"` puts digits and nothing else on
    screen, so on a handset a runtime could not be typed at all — which is why
    every bit written on the phone in week one has a runtime of zero. The
    field is `inputMode="decimal"` and `1.30`, `1,30` and `1:30` all read as
    1:30. They are separators, not decimal fractions, and a lone digit after
    one is the tens of seconds: `1,5` reads as 1:50 with no trailing zero
    owed. Only a bare separator (`1,`) is half-typed, and the field's live
    echo (`1:__`) says so while you type.
52. **A bit form refuses to submit while text sits unadded in the tag box.**
    Tags are assigned by id and must pre-exist (§6.2), so a typed word is not
    a tag — but it looks exactly like one, and saving over it silently is
    indistinguishable from tagging being broken. The form names the word and
    points at the control that would add it. No tag is ever created as a side
    effect of saving a bit; that rule is what §6.2 is protecting.

---

## 14. Resolved questions

All four 0.2 open questions are settled. Recorded here with reasoning so future
sessions don't relitigate them.

1. **`premise` — yes, optional, on Bit not BitVersion.** It survives rewrites
   by design; a changed premise means a different bit. Doubles as the library
   subtitle and the beat-sheet line, which is what earns it a schema slot.
2. **Tags — freeform with autocomplete, stored as a real entity.** Taxonomy
   emerges from use rather than being guessed up front, and the join table
   keeps rename/merge available for when it drifts.
3. **`audience_size_bucket` — yes, buckets not numbers, optional.** Captured at
   show creation, never in the log flow. Room size is what separates "this bit
   is inconsistent" from "this bit was mis-roomed".
4. **Beat-sheet export — yes, as a mode alongside full.** It is the only part
   of the app used *during* a set rather than before one.

### Still open (non-blocking)

- Does the beat sheet need manual line-break control, or is premise-only
  sufficient? Answer after using it once on stage.
- Should tag autocomplete rank by usage frequency or recency? Trivial to change;
  decide when there are enough tags to notice.
