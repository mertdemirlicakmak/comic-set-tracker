# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**6 — Deploy. Met.** All four gates closed: SPA served without a token
(`49e87e9`), CI publishing SHA-tagged images to GHCR, a nightly dump plus a
restore drill that passes on a good dump and fails on a doctored one, and the
phone reaching it at `https://cans-macbook-air.tail642650.ts.net/` —
tailnet-only, not Funnel.

**The host is moving to an always-on Apple Silicon Mac mini**, running
`deploy/compose` rather than Kubernetes: macOS cannot run Linux containers
natively, so k3s there would mean a VM hosting a cluster to run one binary and
one database. The k8s manifests stay as the portable artifact and still work
on minikube. CI now publishes **linux/arm64** to match the mini — single
platform on purpose; milestone 8's test repo will want amd64 added back.

The compose stack was verified on this machine (also Apple Silicon): serves on
loopback, refuses the LAN IP, gated at 401, and its restore drill both passes
on a good dump and fails on a doctored one. Not yet run on the mini itself.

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

**Four bugs from the first week of phone use are fixed and unreleased** —
duration entry, tag loss, no `DeleteShow`, and a log nothing could read back
(spec §13, decisions 49–52). No migration; the deployed instance needs a
rebuilt image and nothing else. Milestone 4 should re-run against them.

Deployed and running on minikube: app + Postgres + backup CronJob in the
`setlist` namespace, hardened (non-root, read-only rootfs, caps dropped —
verified the PDF export still works under it). Reachable via
`make deploy-url`. `milestone-1-bits` lags `main` and can be deleted.

## Known broken / deferred

- **The real material is not where this file said it was.** As of 2026-08-17
  the local compose database holds 4 bits (the Turkish ones written on the
  phone), one venue list, one setlist named `Set`, and one logged show — not
  the 19 real bits and the three named sets (`fade 15`, `Açılış Seti —
  Kadıköy`, `Saturday headline`). Either those moved to the Mac mini or they
  went with a recreated volume. Find out which **before** trusting any dump,
  and note that nothing backs up whichever copy is the real one. This still
  blocks milestone 4.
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
- Bit status is still only settable from the edit screen, so every bit created
  on the phone reads "draft" in the library. That is spec §4.1 working as
  written (create captures, it does not classify) — but a week of use says the
  promotion step is not being found. Decide whether the chip itself should be
  the control before adding a status picker to the create form.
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
6. Two deploy shapes are maintained: `deploy/compose` (what runs on the Mac
   mini) and `deploy/base` + `deploy/minikube` (Kubernetes, spec §8's
   platform-engineering goal, and what a real cluster would use). Same image,
   same drill. Delete the k8s half only if a cluster stops being the plan.
7. Backups reach a second volume, not yet a second machine: `make backup-pull`
   copies dumps to `deploy/backups/`. Off-SITE is unfunded for now — an
   external disk via `DEST=` is the agreed fallback, rclone to a free cloud
   drive the upgrade. Decision 29's *drill* is satisfied; its *off-box* clause
   is half satisfied.

_Promoted to spec §13 this milestone: the LogShow key fallback, the retry
queue's terminal/weather split, the outcome palette rule, and single-replica
`Recreate` (42–45). Then, from the first week of phone use: `DeleteShow`'s
line at the log, `Show.logged` as a bool, duration separators, and the tag-box
submit guard (49–52)._
