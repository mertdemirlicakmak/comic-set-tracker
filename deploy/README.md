# Deploy

Milestone 6: running in the homelab, reachable from the phone.

```
base/       the manifests — namespace, Postgres, the app, the backup CronJob
minikube/   overlay that runs a locally-loaded image instead of pulling
```

## First run

```sh
cp deploy/base/secret.example.env deploy/base/secret.env   # then edit it
make image-load                                            # build + load into minikube
make deploy
make deploy-url                                            # http://localhost:18080
```

`secret.env` is gitignored and holds the bearer token and the database
password. Generate both:

```sh
printf 'AUTH_TOKEN=%s\nPOSTGRES_PASSWORD=%s\n' \
  "$(openssl rand -base64 32)" "$(openssl rand -base64 24)" > deploy/base/secret.env
```

The token is what you type into the app's gate on the phone, and until real
auth lands in v1.5 it is the only thing in front of the material (spec §8.3).

## Which image

CI publishes `ghcr.io/mertdemirlicakmak/comic-set-tracker` on every push to
main, tagged `sha-<commit>` plus a moving `main` (spec §9). The base
kustomization points at `main`; pin the SHA for anything you want to still
work tomorrow:

```sh
cd deploy/base && kustomize edit set image \
  ghcr.io/mertdemirlicakmak/comic-set-tracker=ghcr.io/mertdemirlicakmak/comic-set-tracker:sha-<commit>
```

Two things to know. The repository is private, so the GHCR package is too —
any cluster that pulls needs an `imagePullSecret` built from a PAT with
`read:packages`, or the package made public. minikube sidesteps this: the
`minikube` overlay runs `sha-local`, which `make image-load` puts straight
into the node's runtime. And Kubernetes only re-pulls automatically for the
`latest` tag, so a moving `main` will *not* be picked up by a restart — which
is the second reason to pin SHAs.

## Backups

`setlist-backup` runs `pg_dump -Fc` at 03:00 into its own claim — deliberately
not the database's, since a claim dying and taking both copies with it is the
failure this exists to survive. Each dump is checked with `pg_restore --list`
before it counts, and dumps older than 14 days are pruned after that check, so
a failed dump never deletes good ones.

```sh
make backup-now        # don't wait until 03:00
make restore-drill     # restore the newest dump, diff row counts, drop it
make backup-pull       # copy the dumps out of the cluster
```

**The drill is the point** (decision 29). A backup nobody has restored is a
rumour. It restores into a scratch database beside the live one, never writes
to the live one, and compares every public table's row count. Run it on nights
when nothing is wrong — that is the only time you find out it has quietly
stopped working.

### Off-box, and the free option

On single-node minikube the backup claim is the same disk as the database, so
the CronJob alone survives a dropped volume or a bad migration but not a dead
machine. `make backup-pull` copies the dumps to `deploy/backups/`; point it
somewhere that is genuinely elsewhere:

```sh
DEST=/Volumes/SomeExternalDisk/setlist make backup-pull
```

A dump of a year of material is on the order of tens of kilobytes, so the free
tier of almost anything is enormous headroom. Free destinations worth knowing,
though terms change and some ask for a card even on a free tier — check before
relying on any of them:

- **rclone to a cloud drive you already pay nothing for.** `rclone config`
  once, then `DEST=remote:setlist` semantics via `rclone copy deploy/backups
  remote:setlist`. Genuinely off-site.
- **Backblaze B2 / Cloudflare R2** free tiers, both far larger than needed.

Until one of those is set up, an external disk is the honest fallback: it
survives a dead machine, which is most of the risk, and not a fire, which is
the rest.

## Reaching it from the phone

Not done yet — it needs Tailscale installed and logged in, which only you can
do. The plan, once it is:

1. Install Tailscale on the Mac and on the phone, both signed into the same
   tailnet.
2. `tailscale cert` / MagicDNS gives the Mac an HTTPS name on the tailnet.
3. Point `tailscale serve` at the app. minikube's docker driver does not expose
   the node IP to the macOS host, so something has to bridge — the simplest is
   the port-forward `make deploy-url` already runs:

   ```sh
   make deploy-url                       # in one shell
   tailscale serve --bg 18080            # in another
   ```

4. The phone opens the tailnet hostname over HTTPS. No port-forward on the
   router, nothing public, and the app is reachable from a venue rather than
   only from the sofa — which is what milestone 7 needs.

The honest caveat: minikube on a laptop is not an always-on homelab. The app
is up only while the Mac is awake, minikube is running, and that port-forward
is alive. That is fine for proving the deploy and probably fine for milestone
7's one gig, but a real always-on host is what makes this stop being a demo.
