#!/usr/bin/env bash
# Restore drill — decision 29's actual precondition for deploying.
#
# A backup nobody has restored is a rumour. This takes the newest dump the
# CronJob wrote, restores it into a scratch database beside the real one, and
# compares row counts table by table. It never writes to the live database, so
# it is safe to run any night — and it is meant to be run on nights when
# nothing is wrong, because that is the only time you find out it has quietly
# stopped working.
#
#   deploy/restore-drill.sh                        # newest dump
#   deploy/restore-drill.sh setlist-2026....dump   # a specific one
#
# The whole comparison happens in one throwaway in-cluster pod: it mounts the
# backup claim and reaches the database over the network, so no dump and no
# password ever travels through this machine.
set -euo pipefail

NS="${NAMESPACE:-setlist}"
JOB="restore-drill"
TIMEOUT="${TIMEOUT:-300}"

kube() { kubectl -n "$NS" "$@"; }

# kustomize's secretGenerator appends a content hash, so the name is not
# knowable ahead of time — match on the prefix instead.
secret_name() {
  kube get secret -o name \
    | sed 's|^secret/||' \
    | grep '^setlist-secrets' \
    | head -1
}

main() {
  local secret dump_arg
  secret="$(secret_name)"
  if [[ -z "$secret" ]]; then
    echo "FAIL: no setlist-secrets in namespace $NS. Is the app deployed?" >&2
    exit 1
  fi
  dump_arg="${1:-}"

  kube delete job "$JOB" --ignore-not-found >/dev/null

  manifest "$secret" "$dump_arg" | kube apply -f - >/dev/null
  echo "==> drill running in-cluster (namespace $NS)"

  # Polled rather than `kubectl wait`: waiting on condition=failed returns
  # immediately while that condition does not yet exist, so racing it against
  # condition=complete resolves before the job has done anything and then
  # reports a pass as a failure.
  local succeeded="" failed="" waited=0
  while [[ "$waited" -lt "$TIMEOUT" ]]; do
    succeeded="$(kube get job "$JOB" -o jsonpath='{.status.succeeded}' 2>/dev/null || true)"
    failed="$(kube get job "$JOB" -o jsonpath='{.status.failed}' 2>/dev/null || true)"
    if [[ "$succeeded" == "1" ]] || { [[ -n "$failed" ]] && [[ "$failed" != "0" ]]; }; then
      break
    fi
    sleep 2
    waited=$((waited + 2))
  done

  # The log is the report, whichever way it went — print it before cleaning up.
  kube logs "job/$JOB" 2>/dev/null || true
  kube delete job "$JOB" --ignore-not-found >/dev/null

  if [[ "$succeeded" != "1" ]]; then
    if [[ "$waited" -ge "$TIMEOUT" ]]; then
      echo "DRILL INCONCLUSIVE — job did not finish within ${TIMEOUT}s." >&2
    else
      echo "DRILL FAILED — the dump does not reproduce the live database." >&2
    fi
    exit 1
  fi
}

manifest() {
  local secret="$1" dump_arg="$2"
  cat <<YAML
apiVersion: batch/v1
kind: Job
metadata:
  name: $JOB
spec:
  backoffLimit: 0
  template:
    spec:
      restartPolicy: Never
      securityContext:
        runAsNonRoot: true
        runAsUser: 999
        runAsGroup: 999
        fsGroup: 999
      containers:
        - name: drill
          image: postgres:16
          env:
            - name: PGPASSWORD
              valueFrom:
                secretKeyRef:
                  name: $secret
                  key: POSTGRES_PASSWORD
            - name: DUMP_ARG
              value: "$dump_arg"
          volumeMounts:
            - name: backups
              mountPath: /backups
              readOnly: true
          command:
            - sh
            - -euc
            - |
              PSQL="psql -h setlist-db -U setlist -v ON_ERROR_STOP=1"

              if [ -n "\$DUMP_ARG" ]; then
                dump="/backups/\$(basename "\$DUMP_ARG")"
              else
                dump=\$(ls -1t /backups/setlist-*.dump 2>/dev/null | head -1)
              fi
              if [ -z "\$dump" ] || [ ! -f "\$dump" ]; then
                echo "FAIL: no dump found in the backup volume."
                echo "      Force one with:"
                echo "      kubectl -n $NS create job --from=cronjob/setlist-backup backup-now"
                exit 1
              fi
              echo "==> dump: \$dump (\$(wc -c < "\$dump") bytes)"

              echo "==> restoring into scratch database"
              \$PSQL -d postgres -c "DROP DATABASE IF EXISTS restore_drill;"
              \$PSQL -d postgres -c "CREATE DATABASE restore_drill OWNER setlist;"
              pg_restore -h setlist-db -U setlist -d restore_drill --no-owner "\$dump"

              echo "==> comparing row counts"
              tables=\$(\$PSQL -d setlist -tAc \
                "select tablename from pg_tables where schemaname='public' order by tablename")
              if [ -z "\$tables" ]; then
                echo "FAIL: the live database has no public tables to compare."
                exit 1
              fi

              failed=0
              for t in \$tables; do
                live=\$(\$PSQL -d setlist -tAc "select count(*) from \"\$t\"")
                restored=\$(\$PSQL -d restore_drill -tAc "select count(*) from \"\$t\"")
                if [ "\$live" = "\$restored" ]; then
                  printf '    %-26s %s\n' "\$t" "\$live"
                else
                  printf '    %-26s live=%s restored=%s  MISMATCH\n' "\$t" "\$live" "\$restored"
                  failed=1
                fi
              done

              \$PSQL -d postgres -c "DROP DATABASE IF EXISTS restore_drill;" > /dev/null
              [ "\$failed" -eq 0 ] || exit 1
              echo "DRILL PASSED — \$(echo "\$tables" | wc -w | tr -d ' ') tables restored, all row counts match."
          securityContext:
            readOnlyRootFilesystem: true
            allowPrivilegeEscalation: false
            capabilities:
              drop: ["ALL"]
          resources:
            requests:
              cpu: 50m
              memory: 64Mi
            limits:
              memory: 256Mi
      volumes:
        - name: backups
          persistentVolumeClaim:
            claimName: setlist-backups
YAML
}

main "$@"
