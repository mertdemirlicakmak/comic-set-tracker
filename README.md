# Setlist

A personal system of record for stand-up comedy material: bits, their versions
and durations, setlists, and eventually a log of what was performed where. The
full product and technical contract lives in [`setlist-spec.md`](setlist-spec.md)
— read that (and `CLAUDE.md` for conventions) before changing anything. The API
is defined in Protocol Buffers and served over Connect; the Go binary embeds
and serves the React SPA.

## Prerequisites

- Go 1.26+
- Node 22+ / npm 10+
- [buf](https://buf.build) 1.72+
- Docker with Compose — also required by `make test`, which starts a
  throwaway `postgres:16` container for the integration suite

`sqlc` and `goose` need no local install: both are pinned and run through
`go run` from the `Makefile`.

## Make targets

| Target | What it does |
|---|---|
| `make generate` | `generate-proto` + `generate-sql` |
| `make generate-proto` | `buf generate` — Go (`gen/`) and TS (`web/src/gen`) from the protos |
| `make generate-sql` | `sqlc generate` — `internal/store` from `internal/store/queries` |
| `make sqlc-diff` | fail if `internal/store` is stale relative to the queries |
| `make lint` | `buf lint`, `buf format --diff`, the SQL clock guard, `go vet`, frontend typecheck + eslint (`data-testid` rule) |
| `make breaking` | `buf breaking` against local `main` |
| `make test` | `go test`, **including the Docker-backed integration suite** |
| `make test-unit` | `go test` with `SETLIST_NO_DOCKER=1` — no Docker needed |
| `make migrate` | goose migrations against `DATABASE_URL` (defaults to the compose db) |
| `make up` | full stack via docker compose, **rebuilding the api image** — it bakes the Go binary, so skipping the rebuild silently serves the last build |
| `make dev` | just Postgres in compose, with instructions for running api/web on the host |

Generated code is **committed**; CI fails on drift. Never hand-edit anything
under `gen/`, `web/src/gen`, or `internal/store` (except `store.go`) — change
the `.proto` or the `.sql` and run `make generate`.

## Running locally

Full stack in containers:

```sh
make up
# api:  http://localhost:8080   (AUTH_TOKEN=devtoken)
# web:  http://localhost:5173   (Vite dev server)
# db:   localhost:5433          (postgres/setlist:setlist, db "setlist")
```

The web container installs its own linux `node_modules` into a named volume
(`npm ci` on startup), so the first `make up` takes a minute; host and
container dependencies never mix.

Day-to-day dev (db in Docker, api and web on the host):

```sh
make dev   # starts Postgres and prints the two commands to run
```

Health checks: `curl localhost:8080/healthz` (liveness, always 200) and
`curl localhost:8080/readyz` (readiness, pings Postgres). Everything else
requires `Authorization: Bearer $AUTH_TOKEN`.

The other plain-HTTP endpoint is the PDF export (spec §4.5) — `full` is every
bit's body, `beats` is the one-line-per-bit stage sheet:

```sh
curl -H "Authorization: Bearer devtoken" -OJ \
  "localhost:8080/export/setlist/$SETLIST_ID.pdf?mode=beats"
```

## CI

`.github/workflows/ci.yml` runs on PRs and pushes to main: proto checks (lint,
format, codegen drift, breaking-change detection against the PR base),
backend (vet/build/test), frontend (typecheck/build), and a Docker image
build. Image publishing by commit SHA is deferred until the test-repo
milestone (spec section 9).
