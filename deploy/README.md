# Deploy

Milestone 6: running in the homelab, reachable from the phone.

```
compose/    what actually runs on the always-on Mac mini
base/       Kubernetes manifests — namespace, Postgres, app, backup CronJob
minikube/   overlay that runs a locally-loaded image instead of pulling
```

**Two shapes, on purpose.** The Kubernetes manifests are the portable artifact
and spec §8's platform-engineering goal; they run on minikube today and would
run on a real cluster unchanged. But macOS cannot run Linux containers
natively, so k3s on the mini would mean a Linux VM hosting a cluster to run
one binary and one database — a layer bought for nothing. Compose is the right
level for that host. Both pull the same published image, and both have a
restore drill, because decision 29 does not care which orchestrator you chose.

---

# The Mac mini (production)

Everything below `deploy/compose/`. The app binds to **loopback only**;
`tailscale serve` on the host is the sole way in, so nothing on the house LAN
can reach it — which matters while v1 auth is one static bearer token (§8.3).

```sh
cd deploy/compose
printf 'AUTH_TOKEN=%s\nPOSTGRES_PASSWORD=%s\nSETLIST_TAG=main\nBACKUP_DIR=./backups\n' \
  "$(openssl rand -base64 32)" "$(openssl rand -base64 24)" > .env
make host-up                      # from the repo root
tailscale serve --bg 8080         # puts it on the tailnet over HTTPS
```

The image is **linux/arm64** — the mini is Apple Silicon and CI publishes to
match. An amd64-only image would run under Rosetta, burning CPU on a machine
meant to idle for weeks.

### Making it actually always-on

A Mac mini is a desktop, not a server, and three defaults will bite:

```sh
sudo pmset -a sleep 0          # never sleep
sudo pmset -a autorestart 1    # come back after a power cut
sudo pmset -a womp 1           # wake for network access
```

And the container runtime has to survive a reboot. Docker Desktop is a GUI
app: it only starts once a user logs in, so the mini needs auto-login plus
"Start Docker Desktop when you log in". If you would rather not leave a
desktop session logged in, `colima` is the headless alternative and runs
under `brew services`. Either way, `restart: unless-stopped` on the services
handles everything after the daemon is up.

### Backups here

The `backup` service sleeps until 03:00, dumps, verifies the dump with
`pg_restore --list` before counting it, and prunes past 14 days only after
that check. Dumps land in `BACKUP_DIR` on the **host** filesystem rather than
a named volume, so Time Machine, an external disk, or rclone can be pointed
straight at them — no `docker cp` in the way.

```sh
make host-drill    # restore the newest dump into a scratch db, diff row counts
```

---

# Kubernetes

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

Same idea as the compose deploy, with one extra hop. minikube's docker driver
does not expose the node IP to the macOS host, so a port-forward has to bridge
the gap before `tailscale serve` can see it:

```sh
make deploy-url                       # in one shell
tailscale serve --bg 18080            # in another
```

That port-forward is the weakest link in the chain — a foreground process that
dies on sleep, a closed terminal, or a network blip, and fails silently. The
compose deploy has no equivalent, because the app publishes a host port
directly. On a real cluster the right answer is the Tailscale Kubernetes
operator, which puts a Service on the tailnet and deletes both the
port-forward and `tailscale serve` from the chain.
