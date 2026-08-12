# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**5 — Shows.** Done when: show CRUD plus the minimal mobile log flow.
The backend half is done and committed; **the log flow UI is not built**.

Order is back to the spec's — 5 → 6 → 4 → 7. Milestone 4's stage test wants
the app on a phone, which wants the deploy, so 4 follows 6 rather than
preceding it.

The done-condition here is a HUMAN one (spec §7.2) and cannot be asserted
from this machine: an 8-bit set logged in under 60 seconds, one-handed, at
375px, ≤2 taps from the app root. Build to the constraints, then time it.

## Mid-flight

Backend committed at `408b254`: VenueService, ShowService, LogShow, migration
0004, and the tests. `make lint`, `make test`, `-race`, `sqlc-diff`,
`breaking` and the down/up migration round-trip are green. Protos were
untouched — milestone 0 defined all of this.

Not started: the frontend for venues, shows and the log flow.

`milestone-1-bits` lags `main` and can be deleted.

## Milestone 6 — the deploy gates

Two of the three are still open. Recorded here because they are the reason
milestone 6 cannot start on demand:

1. ~~Auth gated `GET /`, so a cold browser got a raw 401.~~ Fixed at
   `49e87e9`, verified against the real container.
2. **Nothing publishes an image.** CI runs `docker build .` and discards it,
   so there is no artifact to pull. Needs a GHCR push tagged by commit SHA —
   spec §9 deferred this to milestone 8; deploying moves it forward.
3. **No backup, and no restore drill.** Spec §12 and decision 29 make a
   restore drill an explicit precondition.

Undecided: how the phone reaches it. Recommendation on the table is a tailnet
rather than public ingress — v1 auth is one static bearer token, and spec §8.3
is candid that real auth is v1.5.

## Known broken / deferred

- iOS Safari has never been tested with the blob download (`saveBlob` uses an
  `<a download>` on an object URL). The phone is the whole point of milestones
  6–7 — confirm on a real handset before relying on it at a gig.
- `TextField` and `DurationField` render their inline error as a bare `<p>`
  with no `data-testid`, while `FieldError` has one. Decide at milestone 8
  whether the convention covers non-interactive error text.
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

_The settled ones from milestones 1–3 were promoted into `setlist-spec.md`
§13. What is left is genuinely provisional._

1. A lost race on `CreateBitVersion`'s version number returns
   `connect.CodeAborted` — outside §6.1's codes. The `FOR UPDATE` row lock
   makes it unreachable, so it is a backstop, not a path.
2. `errorLogInterceptor` logs any `CodeInternal` cause against the request id
   and replaces the client-visible message with `"internal error"`. The export
   handler is **not** covered by it — it is not Connect — and writes that same
   string by hand. If a third non-Connect handler appears, this belongs in
   middleware instead of in two places.
3. `web/src/lib/errors.ts` reads `buf.validate.Violations` as a fallback,
   because the protovalidate interceptor emits that rather than
   `setlist.v1.ErrorDetail`. Delete the fallback only if a translating
   interceptor is ever added.
4. A setlist conflict **unmounts** the sortable list rather than disabling it.
   A held drag survives the panel appearing above the list, and dnd-kit keeps
   placing rows from rects measured at drag start. Verified, not theorised.
5. `export.canvas.truncate` returns `"…"` when a column is too narrow for even
   one character. Both call sites pass a column tens of points wide so it is
   unreachable; the alternative return was `""`, which deletes a title from
   the page silently.
