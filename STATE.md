# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**5 — Shows: software done, stage test open.** Backend at `408b254`; the
frontend (venues, shows, show forms, the 375px log flow with its offline
retry queue) is built and was driven end-to-end against the real server —
including offline submit → queued → auto-drain on 'online', and a second-log
refusal surfacing for a human decision instead of being dropped or retried.

What remains of the done-condition is the HUMAN half (spec §7.2): an 8-bit
set logged in under 60 seconds, one-handed, on a real phone — which wants the
deploy. Next is milestone 6; order stays 5 → 6 → 4 → 7.

## Mid-flight

Nothing. `milestone-1-bits` lags `main` and can be deleted.

## Milestone 6 — the deploy gates

1. ~~Auth gated `GET /`~~ — fixed at `49e87e9`.
2. **Nothing publishes an image.** CI builds and discards. Needs a GHCR push
   tagged by commit SHA (spec §9 deferred to milestone 8; deploying moves it).
3. **No backup, no restore drill.** Spec §12 / decision 29 make the drill a
   precondition.

Undecided: how the phone reaches it. Tailnet over public ingress is the
recommendation on the table — v1 auth is one static bearer token (§8.3).

## Known broken / deferred

- iOS Safari opens the exported PDF in its viewer instead of saving it —
  confirmed on a real handset. `saveBlob` hands it a `blob:` URL, which
  carries no headers, so the server's `Content-Disposition: attachment` never
  reaches the browser and only the `download` attribute is left, which iOS
  disregards for blobs. Reading it on stage is fine; what is lost is the
  filename, which makes `contentDisposition`'s Turkish-aware naming dead code
  on the one device that matters. A plain `<a href>` would carry the header,
  but the endpoint needs a bearer token — so fixing it wants a signed URL or
  `navigator.share`, both v1.5.
- Inline field errors are bare `<p>`s with no testid — now in four components
  (TextField, DurationField, SelectField, DateField). Decide at milestone 8
  whether the convention covers non-interactive error text.
- The builder's save state is per-tab; same for the log queue (localStorage,
  no cross-tab listener). Fine for one user, known lie if that changes.
- Whether a show is already logged is not on the wire: the log flow only
  finds out at submit (`failed_precondition`, surfaced with retry/discard),
  and the shows list cannot mark logged shows. A `Show.logged_at` is an
  additive v1.5 candidate — it shares the next free field number 9 with the
  deferred `actual_duration_sec`; whichever lands first takes 9.
- `TestService.Seed` is still Unimplemented. When it lands it must go through
  `internal/store`'s queries, never raw SQL.
- `dbtest` does not sweep test databases leaked by a SIGKILLed run against a
  shared `TEST_DATABASE_URL` (a racing sweep is worse than the leak).

## Decisions extending or contradicting the spec

_Settled ones get promoted into `setlist-spec.md` §13; these are provisional._

1. A lost race on `CreateBitVersion`'s version number returns
   `connect.CodeAborted` — outside §6.1's codes; unreachable backstop.
2. `errorLogInterceptor` covers Connect only; the export handler writes
   `"internal error"` by hand. A third non-Connect handler moves this to
   middleware.
3. `web/src/lib/errors.ts` reads `buf.validate.Violations` as a fallback.
   Delete only if a translating interceptor is added.
4. A setlist conflict **unmounts** the sortable list rather than disabling it
   (dnd-kit measures rects at drag start). Verified, not theorised.
5. `export.canvas.truncate` returns `"…"` when a column is too narrow for one
   character; unreachable at both call sites.
6. `LogShow`'s `idempotency_key` is schema-required, but `crypto.randomUUID`
   is secure-context-only: `newLogIdempotencyKey` falls back to
   timestamp+noise over plain http. The queue's replay safety rides on it.
7. Retry-queue code classification (web/src/lib/logQueue.ts): the terminal
   set (invalid_argument, not_found, already_exists, failed_precondition,
   permission_denied, unauthenticated, unimplemented) is held as a visible
   rejection with retry/discard — never silently dropped; everything else
   retries on load, on 'online', and on a 30s heartbeat.
8. Outcome colors may not borrow the reserved ok/alarm or add/del pairs
   (index.css contract): killed/worked/soft run on tungsten/fog, and died
   got the palette's one cold hue, `--color-died-400`.
