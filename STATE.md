# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**6 — Deploy.** Done when it runs in the homelab and the phone reaches it.
All three original gates are closed; what is left is the phone path.

1. ~~Auth gated `GET /`~~ — fixed at `49e87e9`.
2. ~~Nothing publishes an image~~ — CI pushes to GHCR on main, tagged
   `sha-<commit>` plus a moving `main`.
3. ~~No backup, no restore drill~~ — nightly CronJob, and
   `make restore-drill` both passes on a good dump and correctly fails on a
   doctored one. Verified, not assumed.

4. ~~The phone cannot reach it~~ — verified on a real handset at
   `https://cans-macbook-air.tail642650.ts.net/`, tailnet-only (not Funnel).

So milestone 6 is functionally met. What is provisional is the HOST, not the
network: the chain runs through `kubectl port-forward` (a foreground process
that dies on sleep or a closed terminal), minikube (a development cluster that
needs a manual start after reboot), and a laptop. Tailscale itself is the one
production-grade link and should stay.

Milestone 5's human half is still open: the 60-second one-handed log, which
now has nothing blocking it. Order stays 5 → 6 → 4 → 7.

## Mid-flight

Deployed and running on minikube: app + Postgres + backup CronJob in the
`setlist` namespace, hardened (non-root, read-only rootfs, caps dropped —
verified the PDF export still works under it). Reachable via
`make deploy-url`. `milestone-1-bits` lags `main` and can be deleted.

## Known broken / deferred

- iOS Safari renders the exported PDF instead of saving it (confirmed on a
  handset). `saveBlob`'s `blob:` URL carries no headers, so the server's
  `Content-Disposition: attachment` never arrives and only `download` is left,
  which iOS ignores for blobs. Reading on stage is fine; the filename is what
  is lost. A plain `<a href>` would fix it but the endpoint needs a token — so
  a signed URL or `navigator.share`, both v1.5.
- Inline field errors are bare `<p>`s with no testid, in four components.
  Decide at milestone 8 whether the convention covers non-interactive text.
- The builder's save state is per-tab; same for the log queue (localStorage,
  no cross-tab listener). Fine for one user, known lie if that changes.
- Whether a show is already logged is not on the wire: the log flow finds out
  at submit, and the shows list cannot mark logged shows. `Show.logged_at` is
  an additive v1.5 candidate, sharing next free field number 9 with the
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
6. The deploy is **minikube on the laptop**, not an always-on box. It proves
   the manifests and is probably enough for milestone 7's one gig, but the app
   is up only while the Mac is awake, minikube runs, and the port-forward
   lives. A real host is what stops this being a demo.
7. Backups reach a second volume, not yet a second machine: `make backup-pull`
   copies dumps to `deploy/backups/`. Off-SITE is unfunded for now — an
   external disk via `DEST=` is the agreed fallback, rclone to a free cloud
   drive the upgrade. Decision 29's *drill* is satisfied; its *off-box* clause
   is half satisfied.

_Promoted to spec §13 this milestone: the LogShow key fallback, the retry
queue's terminal/weather split, the outcome palette rule, and single-replica
`Recreate` (42–45)._
