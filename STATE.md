# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**6 — Deploy.** Done when: running in the homelab, reachable from phone.
Milestones 0–3 are done. **5 (Shows) is deliberately deferred until after 6**
— getting the taping-useful half onto a phone is what makes milestone 4's
stage test real, so the order is 3 → 6 → 4 → 5 → 7.

Three things gate the deploy. The first is now done:

1. ~~Auth gated `GET /`, so a cold browser got a raw 401.~~ Fixed: non-API
   `GET`/`HEAD` serve the SPA, everything carrying material stays gated
   (spec §8.3). Verified against the real container, not the dev server.
2. **Nothing publishes an image.** CI runs `docker build .` and discards it,
   so there is no artifact to pull. Needs a GHCR push tagged by commit SHA —
   spec §9 deferred this to milestone 8; deploying moves it forward.
3. **No backup, and no restore drill.** Spec §12 and decision 29 make a
   restore drill an explicit precondition for this milestone.

Not yet decided: how the phone reaches it. Recommendation on the table is a
tailnet rather than public ingress — v1 auth is one static bearer token, and
spec §8.3 is candid that real auth is v1.5.

## Mid-flight

`main` is pushed and matches `origin/main` through milestone 3. The **auth
exemption is written but not committed**: `internal/server/middleware.go`,
its tests, and the §8.3 edit. `make lint`, `make test` and `-race` are green,
and it was verified against the rebuilt container rather than the dev server —
cold `GET /` and deep links serve the SPA, `setlist.v1.*` and `/export` are
401 on every method, and both still work with the token.

`milestone-1-bits` lags `main` and can be deleted.

Nothing on the deploy itself has started: no manifests, no registry push, no
backup script.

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
