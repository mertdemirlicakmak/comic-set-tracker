# CLAUDE.md — Setlist

Durable conventions for this repo. Read `setlist-spec.md` for *why* anything is
the way it is; read `STATE.md` for where the work currently stands.

## Three files, kept separate

- **`CLAUDE.md`** (this file) — conventions and commands. Changes rarely.
- **`setlist-spec.md`** — the contract. When a decision changes, **edit the
  spec**. Never record a decision change anywhere else; two sources drift and
  then neither is trusted.
- **`STATE.md`** — current position. Rewritten constantly, ~40 lines.

## STATE.md — read first, write last

**At the start of any session, read `STATE.md` before doing anything else.** It
is the only thing that carries context across sessions; without it every
session after a gap begins with twenty minutes of archaeology.

**At the end of any task that changes state, update `STATE.md`.** State changes
include: finishing or abandoning a piece of work, hitting a milestone's
done-condition, breaking something, deferring something, or making an
implementation decision that extends or contradicts the spec.

`STATE.md` holds exactly four things:

1. Current milestone and its done-condition
2. What is mid-flight right now
3. Known-broken things and deferred TODOs
4. Decisions made during implementation that extend or contradict the spec

It is **not** a log of completed work — `git log` does that better. Do not
append a changelog to it. Keep it around 40 lines by deleting what is no longer
true. If item 4 grows into a real decision rather than a note, promote it into
`setlist-spec.md` and delete it from `STATE.md`.

## Stack

- **Schema/API:** Protocol Buffers (proto3) over Connect. `buf` for lint,
  format, breaking-change detection, codegen. protovalidate for validation.
- **Backend:** Go 1.22+, PostgreSQL 16, `sqlc` (type-safe Go from raw SQL),
  `goose` (migrations), `testcontainers-go` (integration tests), `gopdf` or
  `maroto` (PDF).
- **Frontend:** React 18 + TypeScript, Vite, `@connectrpc/connect-web` with the
  generated client, TanStack Query, `dnd-kit`, Tailwind.
- **Infra:** Docker multi-stage into distroless, docker-compose for local dev,
  homelab Kubernetes, GitHub Actions CI.

## Commands

Wired in the `Makefile` — this list mirrors it; when a recipe changes, change
this list in the same commit.

```
make generate    # buf generate — regenerate Go (gen/) + TS (web/src/gen) from protos
make lint        # buf lint + buf format --diff + go vet ./... + web typecheck + web eslint
make breaking    # buf breaking against local main
make test        # go test ./...   (no frontend tests yet)
make migrate     # goose up against DATABASE_URL (CLI pinned to go.mod's goose version)
make up          # docker compose up — db + api (embedded SPA) + Vite dev container
make dev         # db only in compose; prints the commands to run api + web on the host
```

The web eslint config exists for one job: enforcing the `data-testid`
convention below. Do not grow it into a general style gate.

## Rules that are not negotiable

**Protos are the source of truth.** Never hand-edit anything under `gen/`.
Change the `.proto` and regenerate. A generated-code drift check runs in CI and
will fail the build.

**Never renumber or reuse a proto field number.** New fields are *added* with a
fresh number. Removed fields get `reserved`. Renumbering to tidy things up
silently breaks wire compatibility, and `buf breaking` is the only thing
standing between that and production.

**Every RPC takes a dedicated `XRequest` and returns a dedicated `XResponse`.**
Never a bare entity, never `google.protobuf.Empty`. This is what keeps adding a
field a non-breaking change.

**Collection updates are full replaces.** `ReorderSetlist` takes the complete
ordered item list (membership changes included — there is no add/remove RPC);
`CreateBit`/`UpdateBit` take the complete `tag_ids` list. Optimistic
concurrency via an explicit `expected_version` field on the setlist; mismatch
returns `failed_precondition`.

**`bit_version_id` is snapshotted server-side** at log time, and `cut` rows
are derived server-side from the setlist. The client sends performed entries
only — never versions, never cuts.

**`data-testid` on every interactive element**, format
`{screen}-{element}-{identifier}` — e.g. `setlist-item-drag-handle-3`. Enforced
by lint rule.

**Time comes from the injected clock, never `time.Now()` directly.** An
`x-test-now` header overrides it when `APP_ENV=test`.

**JSON transport stays enabled in every environment.** The separate test repo
calls the API over plain HTTP/JSON.

## Proto conventions

- One package: `setlist.v1`, in `proto/setlist/v1/`.
- Test-only `TestService` (`Seed`, `Reset`) lives in `setlist.test.v1`,
  registered on the mux only when `APP_ENV=test`, and is excluded from
  `buf breaking`.
- IDs are UUIDv7 carried as `string`. Timestamps are
  `google.protobuf.Timestamp`.
- Optional scalars use `optional` (explicit presence), not sentinel values.
- Enums are prefixed and start at `_UNSPECIFIED = 0`.
- Pagination is AIP-158: `page_size` / `page_token` in, `next_page_token` out.
- Mutating RPCs take an `idempotency_key`.
- Errors are Connect codes (`invalid_argument`, `not_found`,
  `failed_precondition`, `already_exists`) with `ErrorDetail` messages carrying
  field paths.

## What is deliberately *not* Connect

PDF export (`GET /export/setlist/{id}.pdf?mode=full|beats`), `/healthz`, and
`/readyz` are plain `net/http` handlers on the same server. This asymmetry is
intentional — don't "fix" it by moving them onto the Connect mux.

## Scope discipline

v1 is frozen (spec §5). Anything new goes to v2. In particular, do not build:
derived metrics or scoring, collaboration, offline sync, file attachments,
background job processing, or AI features. Real auth is v1.5 — v1 uses a single
bearer token from an env var, on purpose.

If a task seems to require something in the "explicitly out" list, stop and say
so rather than building it.
