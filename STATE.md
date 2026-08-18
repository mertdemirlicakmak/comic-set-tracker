# STATE

_Current position only. Not a changelog — that's `git log`. Rewrite freely;
delete what is no longer true._

## Current milestone

**6 — Deploy: met.** What "deployed" means was settled on 2026-08-18: the
Mac mini's `tailscale serve` proxies to the DEV compose stack (Vite on
5173, working tree, dev db) and the owner blessed that arrangement. The dev
stack now restarts on boot and its database — the real material — is dumped
nightly by the same sidecar/drill pair as `deploy/compose` (`make
dev-backup-now`, `make dev-drill`; first dump taken, drill passed).
`deploy/compose` and the k8s manifests remain the portable artifacts.

**8 — Test repo: groundwork done, gate not yet run.** `TestService.Seed` is
implemented (fixture "basic", through `internal/store`, covered by the
Docker suite) and CI publishes linux/amd64 + arm64 again. The repo lives at
`../setlist-tests` — pytest + httpx over JSON, a Playwright smoke over the
SPA, verified green (13 API + 1 UI) against a locally built image. Done
when its workflow is green against a **published** tag, which needs: the
app repo pushed (CI publishes the image), setlist-tests pushed to GitHub,
one `e2e` workflow run. Nothing has been pushed — the owner pushes.

**Next field work: 4 — Use it, then 7 — Log it**, both possible the same
night. Milestone 5's last half — an 8-bit set logged in under 60 seconds,
one-handed — needs only a desk and a phone. Milestone 7 gates v2.

## Mid-flight

Nothing. The working tree is clean and everything above is committed.

## Known broken / deferred

- Backups reach `./backups` on the same machine; off-box is still unfunded
  (decision 29's off-box half: external disk or rclone, v-next).
- iOS Safari renders the exported PDF instead of saving it — `blob:` URLs
  carry no Content-Disposition. Signed URL or `navigator.share`, v1.5.
- Inline field errors are bare `<p>`s with no testid, in four components.
  Decide at milestone 8 whether the convention covers non-interactive text.
- Builder save state, log queue, and bit drafts are per-tab localStorage
  with no cross-tab listener. Fine for one user, known lie if that changes.
- Bit status is only settable from the edit screen; a week of phone use
  says the promotion step is not being found. Decide whether the status
  chip itself should be the control before adding a picker to create.
- `dbtest` does not sweep test databases leaked by a SIGKILLed run against
  a shared `TEST_DATABASE_URL` (a racing sweep is worse than the leak).

## Decisions extending or contradicting the spec

_Settled ones get promoted into `setlist-spec.md` §13; these are provisional._

1. A lost race on `CreateBitVersion`'s version number returns
   `connect.CodeAborted` — outside §6.1's codes; unreachable backstop.
2. `errorLogInterceptor` covers Connect only; the export handler writes
   `"internal error"` by hand. A third non-Connect handler moves this to
   middleware.
3. `web/src/lib/errors.ts` reads `buf.validate.Violations` as a fallback.
   Delete only if a translating interceptor is added.
4. A setlist conflict **unmounts** the sortable list rather than disabling
   it (dnd-kit measures rects at drag start). Verified, not theorised.
5. `export.canvas.truncate` returns `"…"` when a column is too narrow for
   one character; unreachable at both call sites.
6. Two deploy shapes are maintained (compose + k8s), same image, same
   drill — plus the blessed dev stack above, which is neither and is what
   actually serves. Revisit if that ever stops being acceptable.
7. Backups reach a second volume, not a second machine (see deferred).
8. Live save on the writing forms: localStorage mirror, restore on mount,
   discard affordance; revise drafts keyed to their base version.
9. Body fields show a word count and spoken-time estimate at 75 words a
   minute (owner's pace), display-only, rounded to a quarter minute.
