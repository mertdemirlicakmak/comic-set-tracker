# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**2 — Setlists.** Done when: the builder reorders by drag-and-drop and the
duration math is right. **The done-condition is met**, as is milestone 1's.
Next is milestone 3 (export: print-ready PDF of a setlist).

## Mid-flight

Branch `milestone-1-bits` is at `d5f4138`, which landed both milestones in one
commit; the working tree is clean and **not yet merged to `main` or pushed**.
`make lint`, `make test`, `make breaking` and `make sqlc-diff` are green;
regenerating protos and SQL is a no-op. 85 Go tests, `-race` clean, on one
`postgres:16` container.

Both frontends have been driven through Chrome against a live server, because
passing typecheck is not evidence a screen works: 60 checks for bits (prefill,
keyset pagination, the diff gutters' leading *and* trailing gaps, the tag
picker's `already_exists` recovery under a forced race) and 51 for setlists
(both drag paths, a forced version conflict and its recovery, an archived bit
surviving a reorder, the duration meter). Those scripts are deliberately **not**
in the repo — frontend tests belong to the separate test repo (milestone 8).

## Known broken / deferred

- Prod serving gap: bearer auth gates `GET /` too (confirmed still 401 on `/`
  and on every deep link), so a fresh browser gets a raw 401 and TokenGate
  only renders via the Vite dev server. Every milestone adds deep links to the
  blast radius. Exempt non-API GET paths, keeping `/setlist.v1/`,
  `/setlist.test.v1/` and `/export` gated, **before milestone 6**.
- `TextField` and `DurationField` render their inline error as a bare `<p>`
  with no `data-testid`, while `FieldError` has one. Nothing is wrong on
  screen, but the test repo has to assert those by sentence. Decide at
  milestone 8 whether the convention covers non-interactive error text.
- The builder's save state is per-tab. Two tabs on one setlist collide and the
  loser gets the conflict panel — correct, but there is no push, so it only
  finds out when it next writes. Fine for one user.
- `Show.actual_duration_sec` has no wire field; add at v1.5 with actuals
  capture (next free field number 9). Additive.
- `TestService.Seed` is still Unimplemented. When it lands it must go through
  `internal/store`'s queries, never raw SQL, or fixtures drift from handlers.
- `dbtest` does not sweep test databases leaked by a SIGKILLed run against a
  shared `TEST_DATABASE_URL`. Container runs cannot leak; a heuristic sweep
  that can race a concurrent suite is worse than the leak.

## Decisions extending or contradicting the spec

_The settled ones from milestones 1 and 2 were promoted into
`setlist-spec.md` §13 ("Added in 0.9"). What is left is genuinely provisional._

1. A lost race on `CreateBitVersion`'s version number returns
   `connect.CodeAborted` — outside §6.1's codes. The `FOR UPDATE` row lock
   makes it unreachable, so it is a backstop, not a path.
2. `errorLogInterceptor` logs any `CodeInternal` cause against the request id
   and replaces the client-visible message with `"internal error"`. This also
   covers `TestService.Reset`, which used to return its raw cause.
3. `web/src/lib/errors.ts` reads `buf.validate.Violations` as a fallback,
   because the protovalidate interceptor emits that rather than
   `setlist.v1.ErrorDetail`. Delete the fallback only if a translating
   interceptor is ever added.
4. A setlist conflict **unmounts** the sortable list rather than disabling it.
   A held drag survives the panel appearing above the list, and dnd-kit keeps
   placing rows from rects measured at drag start — landing a row on top of
   the panel explaining why it will not save. Verified, not theorised.
