import { Code, ConnectError } from "@connectrpc/connect";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useSyncExternalStore } from "react";
import type { Outcome } from "../gen/setlist/v1/common_pb";
import { showClient } from "./clients";
import { errorMessage } from "./errors";
import { qk } from "./queries";

// The show log's retry queue (spec §7.2): submit is optimistic, the request
// is written to localStorage BEFORE the first send, and it survives a dead
// basement connection, a closed tab, and a phone going in a pocket. LogShow
// is the one RPC designed for this — idempotency_key is schema-required and
// server-enforced (spec §6.1), so replaying a request whose response was
// lost returns the recorded log instead of double-writing it.
//
// One entry per show: enqueue replaces, because one log per show is the
// server's rule too (spec §6.5). Single-tab, like the builder's save state —
// the queue re-reads storage on every mutation but does not listen for
// another tab's writes.

export interface PendingEntry {
  bitId: string;
  outcome: Outcome;
}

export interface PendingLog {
  showId: string;
  setlistId: string;
  entries: PendingEntry[];
  notes?: string;
  idempotencyKey: string;
  // What the receipt shows while the server has not answered yet. Cuts are
  // derived server-side (spec §6.5); this count is the client's own view of
  // the same derivation.
  cutCount: number;
  // Set when the server rejected the log outright (a terminal code). The
  // entry stays until a human retries or discards it — silently dropping a
  // set's record is the one failure this queue exists to prevent.
  rejection?: string;
}

const QUEUE_KEY = "setlist.logQueue";

// useSyncExternalStore needs getSnapshot to return the SAME reference until
// something changed, so the parsed queue is cached and re-read only on write.
let cached: PendingLog[] = load();
const listeners = new Set<() => void>();

function load(): PendingLog[] {
  try {
    const raw = localStorage.getItem(QUEUE_KEY);
    if (raw === null) {
      return [];
    }
    const parsed: unknown = JSON.parse(raw);
    return Array.isArray(parsed) ? (parsed as PendingLog[]) : [];
  } catch {
    return [];
  }
}

function write(next: PendingLog[]): void {
  cached = next;
  localStorage.setItem(QUEUE_KEY, JSON.stringify(next));
  for (const listener of listeners) {
    listener();
  }
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function getSnapshot(): PendingLog[] {
  return cached;
}

export function enqueueLog(log: PendingLog): void {
  write([...cached.filter((p) => p.showId !== log.showId), log]);
}

export function discardLog(showId: string): void {
  write(cached.filter((p) => p.showId !== showId));
}

function clearRejection(showId: string): void {
  write(
    cached.map((p) =>
      p.showId === showId ? { ...p, rejection: undefined } : p,
    ),
  );
}

function markRejected(showId: string, message: string): void {
  write(
    cached.map((p) => (p.showId === showId ? { ...p, rejection: message } : p)),
  );
}

// Codes where a replay can never succeed as-is: the request itself is the
// problem, and hammering it would just re-earn the same answer. Everything
// else — unavailable, deadline, unknown (a dropped fetch), internal — is
// weather, and the entry stays queued for the next drain. unauthenticated is
// terminal-but-recoverable: it surfaces as a rejection whose retry button
// works once the token is fixed.
const TERMINAL = new Set<Code>([
  Code.InvalidArgument,
  Code.NotFound,
  Code.AlreadyExists,
  Code.FailedPrecondition,
  Code.PermissionDenied,
  Code.Unauthenticated,
  Code.Unimplemented,
]);

let draining = false;

// Sends what is sendable, oldest first. Stops at the first network-shaped
// failure — if the basement has no signal, the second entry will not fare
// better than the first. Re-entrant calls collapse into the running drain.
export async function drainLogQueue(
  onLogged?: (showId: string) => void,
): Promise<void> {
  if (draining) {
    return;
  }
  draining = true;
  try {
    for (const log of [...cached]) {
      if (log.rejection !== undefined) {
        continue;
      }
      try {
        await showClient.logShow({
          showId: log.showId,
          setlistId: log.setlistId,
          entries: log.entries,
          notes: log.notes,
          idempotencyKey: log.idempotencyKey,
        });
        discardLog(log.showId);
        onLogged?.(log.showId);
      } catch (err) {
        if (err instanceof ConnectError && TERMINAL.has(err.code)) {
          markRejected(log.showId, errorMessage(err));
          continue;
        }
        break;
      }
    }
  } finally {
    draining = false;
  }
}

export function useLogQueue(): PendingLog[] {
  return useSyncExternalStore(subscribe, getSnapshot);
}

// The one way the app sends a queued log: drain plus the invalidation a
// success implies (LogShow can save a setlist override back onto the show).
export function useLogDrain(): () => Promise<void> {
  const queryClient = useQueryClient();
  return useCallback(
    () =>
      drainLogQueue(() => {
        void queryClient.invalidateQueries({ queryKey: qk.showsRoot });
      }),
    [queryClient],
  );
}

export function useRetryLog(): (showId: string) => Promise<void> {
  const drain = useLogDrain();
  return useCallback(
    (showId: string) => {
      clearRejection(showId);
      return drain();
    },
    [drain],
  );
}

// Mounted once, in App: drains on load, when the browser says the network is
// back, and on a slow heartbeat while something is waiting. The heartbeat
// exists because 'online' is a liar on a phone with one bar.
export function useLogQueueAutoDrain(): void {
  const drain = useLogDrain();
  const queue = useLogQueue();
  const waiting = queue.some((log) => log.rejection === undefined);

  useEffect(() => {
    if (!waiting) {
      return;
    }
    void drain();
    const onOnline = () => void drain();
    window.addEventListener("online", onOnline);
    const heartbeat = setInterval(() => void drain(), 30_000);
    return () => {
      window.removeEventListener("online", onOnline);
      clearInterval(heartbeat);
    };
  }, [waiting, drain]);
}
