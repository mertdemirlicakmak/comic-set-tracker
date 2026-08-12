# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**3 — Export.** Done when: a print-ready PDF of a setlist. **The
done-condition is met**, as are milestones 1's and 2's. Next is milestone 4,
which is not a coding task: build one setlist in the app and take it on stage.
It is the first real gate (spec §10).

## Mid-flight

Branch `milestone-1-bits`. Milestones 1 and 2 are committed at `d5f4138`;
**milestone 3 is written but not committed**, and nothing is pushed or merged
to `main`. `make lint`, `make test`, `make breaking` and `make sqlc-diff` are
green, `-race` clean. No proto or SQL changed. `go mod tidy` promoted `gopdf`
and `golang.org/x/image` to direct requires — an earlier session had left them
marked `// indirect`.

The endpoint was driven end-to-end against a live server on a real Turkish
setlist: both modes 200 with correct headers, and 401/400/400/404/404 for no
token, bad mode, bad id, unknown id, wrong extension. Both PDFs were rendered
to image and read — the beat sheet's meta line matches what `ReorderSetlist`
returned, and ş ğ ı İ ö ç are all correct.

The UI **has** now been clicked, and it found a real hole: `/export/...`
returned `index.html` with a 200 and the browser saved it as an unopenable
1 kB "PDF". Both halves are fixed — the whole `/export/` namespace 404s, and
the client rejects a 200 whose content type is not a PDF. Verified through
`make up` on :8080: `ListBits` returns rows and the download is a 22 KB PDF.

`make up` now passes `--build`. It did not, and the compose api image was
three days stale, so the app served the milestone-0 skeleton (every RPC 501)
while the source was green. Two bug reports came out of that before the image
was suspected.

## Known broken / deferred

- Prod serving gap: bearer auth gates `GET /` too, so a fresh browser gets a
  raw 401 and TokenGate only renders via the Vite dev server. Every milestone
  adds deep links to the blast radius. Exempt non-API GET paths, keeping
  `/setlist.v1/`, `/setlist.test.v1/` and `/export` gated, **before milestone
  6**.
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
