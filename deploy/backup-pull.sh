#!/usr/bin/env bash
# Pulls the dumps out of the cluster — the "off-box" half of decision 29.
#
# On a single-node minikube the backup claim lives on the same disk as the
# database, so the CronJob alone survives a dropped volume or a bad migration
# but not a dead machine. This copies the dumps somewhere else. Point DEST at
# an external disk, or at an rclone remote (see deploy/README.md) once you
# have somewhere off-site to put them.
#
#   deploy/backup-pull.sh                      # -> deploy/backups/
#   DEST=/Volumes/Backup/setlist deploy/backup-pull.sh
set -euo pipefail

NS="${NAMESPACE:-setlist}"
DEST="${DEST:-$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/backups}"
POD="setlist-backup-pull"

kube() { kubectl -n "$NS" "$@"; }

cleanup() { kube delete pod "$POD" --ignore-not-found --wait=false >/dev/null 2>&1 || true; }
trap cleanup EXIT

mkdir -p "$DEST"

# A sleeping pod with the claim mounted, purely so kubectl cp has something to
# copy out of. The CronJob's own pods are gone by the time anyone looks.
kube delete pod "$POD" --ignore-not-found >/dev/null
kube apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: $POD
spec:
  restartPolicy: Never
  securityContext:
    runAsNonRoot: true
    runAsUser: 999
    runAsGroup: 999
    fsGroup: 999
  containers:
    - name: hold
      image: postgres:16
      command: ["sleep", "300"]
      volumeMounts:
        - name: backups
          mountPath: /backups
          readOnly: true
      securityContext:
        readOnlyRootFilesystem: true
        allowPrivilegeEscalation: false
        capabilities:
          drop: ["ALL"]
  volumes:
    - name: backups
      persistentVolumeClaim:
        claimName: setlist-backups
YAML

kube wait --for=condition=ready "pod/$POD" --timeout=120s >/dev/null

names="$(kube exec "$POD" -- sh -c 'ls -1 /backups/setlist-*.dump 2>/dev/null || true')"
if [[ -z "$names" ]]; then
  echo "Nothing to pull: the backup volume holds no dumps yet." >&2
  echo "Force one with: kubectl -n $NS create job --from=cronjob/setlist-backup backup-now" >&2
  exit 1
fi

count=0
while IFS= read -r remote; do
  [[ -n "$remote" ]] || continue
  local_name="$DEST/$(basename "$remote")"
  # Skip what is already here: this is meant to be run on a timer, and
  # re-copying a fortnight of dumps every night is pointless traffic.
  if [[ -f "$local_name" ]]; then
    continue
  fi
  kube cp "$POD:$remote" "$local_name" >/dev/null 2>&1
  echo "pulled $(basename "$remote") ($(wc -c < "$local_name" | tr -d ' ') bytes)"
  count=$((count + 1))
done <<< "$names"

echo "$count new dump(s) in $DEST"
