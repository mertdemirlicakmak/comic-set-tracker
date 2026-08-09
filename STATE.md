# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**0 — Skeleton.** Done when: protos defined, `buf generate` wired, Go +
Postgres + React running in compose, `/healthz` green, CI runs lint + breaking
+ drift check on PR, and the deterministic clock is in place.

## Mid-flight

Milestone 0 built, verified locally, committed to main. Remaining to fully
close it: confirm the CI run on this push is green, and let the first real PR
(milestone 1) prove `buf breaking` — that job only runs on PRs and has never
executed anywhere.

## Known broken / deferred

- Prod serving gap: bearer auth gates `GET /` too, so a fresh browser gets a
  raw 401 and TokenGate only renders via the Vite dev server. Exempt non-API
  GET (SPA/static) paths from auth — keeping Connect paths and `/export`
  gated — **before milestone 6** or the deployed app is unusable from a phone.
- `Show.actual_duration_sec` (server-computed, §4.3) has no wire field yet;
  add at v1.5 with actuals capture (next free field number 9). Additive.
- `go test ./...` sweeps a stray Go package inside `web/node_modules`
  (flatted); builds clean today, could break the module walk someday. Cheap
  hardening if it bites: exclude `web/` from the Go module.

## Decisions extending or contradicting the spec

None — milestone 0's contract decisions were promoted into the spec (0.7,
§4.1/§6.2/§6.5/§6.6). Build-level notes live in code review history, not here.
