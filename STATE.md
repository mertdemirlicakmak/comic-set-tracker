# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**6 — Deploy. Met.** All four gates closed: SPA served without a token
(`49e87e9`), CI publishing SHA-tagged images to GHCR, a nightly dump plus a
restore drill that passes on a good dump and fails on a doctored one, and the
phone reaching it at `https://cans-macbook-air.tail642650.ts.net/` —
tailnet-only, not Funnel.

Provisional is the HOST, not the network: the chain runs through
`kubectl port-forward` (a foreground process that dies on sleep or a closed
terminal), minikube (a dev cluster needing a manual start after reboot), and a
laptop. Tailscale is the one production-grade link and stays. A small
always-on box running k3s is the agreed destination, unbought.

**Next: 4 — Use it, then 7 — Log it.** Both need a real gig and both can be
the SAME night: build the setlist in the app, take the beat sheet on stage,
log it from the parking lot. Milestone 5's last half — an 8-bit set logged in
under 60 seconds, one-handed — needs only a desk and a phone.

Milestone 4's *gating* purpose is spent. The spec put it before the logging
half so that a builder not worth using would be found before that work was
done; the work is done. What survives is its real value: finding out on stage
what needs fixing. Milestone 8 (test repo) is the only remaining milestone
that is code rather than field work.

## Mid-flight

Deployed and running on minikube: app + Postgres + backup CronJob in the
`setlist` namespace, hardened (non-root, read-only rootfs, caps dropped —
verified the PDF export still works under it). Reachable via
`make deploy-url`. `milestone-1-bits` lags `main` and can be deleted.

## Known broken / deferred

- **The deployed app holds none of the real material — this blocks milestone
  4.** The cluster database has 8 synthetic bits and one seeded setlist. The
  19 real bits and the actual sets (`fade 15`, `Açılış Seti — Kadıköy`,
  `Saturday headline`) exist only in the local compose database, which nothing
  backs up and no phone can reach. Move them before the gig: `pg_dump` from
  compose, `pg_restore` into the cluster — the same path `restore-drill.sh`
  already exercises.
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
