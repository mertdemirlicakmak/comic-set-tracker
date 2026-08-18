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

**The phone is served by the DEV stack on this host (the Mac mini), live.**
Observed 2026-08-18: `tailscale serve` on cans-mac-mini proxies to
127.0.0.1:5173 — the root compose file's Vite container, which serves the
working tree (uncommitted code included) and writes into the dev compose db.
So the four week-one fixes (49–52), the live save (decision 8) and the word
meter (decision 9) are all already in the phone's hands. `deploy/compose` is
not what is serving — the owner is happy with this arrangement for now
(2026-08-18), so the dev stack on the mini IS the deployment until that
changes.

Decision 51 took two rounds of phone feedback on 2026-08-18: its promised
half-typed echo was never implemented (the field went straight to the alarm
hint, which read as "runtime still cannot be typed"), and demanding a second
seconds digit was itself wrong — `1,5` now reads as 1:50, no trailing zero
owed. Echo in, spec's 51 amended, alarm only when no digit can rescue the
text.

Deployed and running on minikube: app + Postgres + backup CronJob in the
`setlist` namespace, hardened (non-root, read-only rootfs, caps dropped —
verified the PDF export still works under it). Reachable via
`make deploy-url`. `milestone-1-bits` lags `main` and can be deleted.

## Known broken / deferred

- **Material question closed by the owner (2026-08-18): there are no DB
  issues.** The phone writes into this machine's dev compose db (`db-data`
  volume) via the serve chain above, and that copy is the real one. What
  remains true: **nothing backs it up** — the nightly dump machinery targets
  the k8s and `deploy/compose` stacks, not the dev stack that is actually
  live. Milestone 4 is no longer blocked.
- iOS Safari renders the exported PDF instead of saving it (confirmed on a
  handset). `saveBlob`'s `blob:` URL carries no headers, so the server's
  `Content-Disposition: attachment` never arrives and only `download` is left,
  which iOS ignores for blobs. Reading on stage is fine; the filename is what
  is lost. A plain `<a href>` would fix it but the endpoint needs a token — so
  a signed URL or `navigator.share`, both v1.5.
- Inline field errors are bare `<p>`s with no testid, in four components.
  Decide at milestone 8 whether the convention covers non-interactive text.
- The builder's save state is per-tab; same for the log queue and the bit
  forms' live-save drafts (localStorage, no cross-tab listener). Fine for one
  user, known lie if that changes.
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
8. Live save on the two writing forms (bit-new, bit-revise): every change
   mirrors to localStorage (`web/src/lib/drafts.ts`), restored on mount with
   a discard affordance, cleared by a successful submit. Local on purpose —
   not server autosave (a half-written bit fails validation, keystrokes are
   not versions, and a show is where the network is worst) and not §5's
   offline sync. A revise draft is keyed to its base version and dropped when
   the base moves on. Born from losing a bit written at a show (2026-08-17).
9. The body fields carry a word count and a spoken-time estimate at 75 words
   a minute (the owner's measured pace, a constant in `format.ts`), rounded
   to a quarter minute. Display-only editor chrome beside the character
   counter — never stored, never sent, so not §5's out-of-scope derived
   metrics.

_Promoted to spec §13 this milestone: the LogShow key fallback, the retry
queue's terminal/weather split, the outcome palette rule, and single-replica
`Recreate` (42–45). Then, from the first week of phone use: `DeleteShow`'s
line at the log, `Show.logged` as a bool, duration separators, and the tag-box
submit guard (49–52)._
