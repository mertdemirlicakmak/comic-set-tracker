import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { LIMITS } from "./validate";

// Durations are typed the way a comic says them: "4:30" is four and a half
// minutes, and a bare "4" is four minutes, not four seconds. Seconds are what
// the wire carries (estimated_duration_sec), so parse in one place.
const DURATION = /^(\d{1,3})(?::([0-5]\d))?$/;

// Returns whole seconds, or null when the text is not a duration this app
// would accept — including over the proto's cap, so the form can say so
// before the server does. An empty box is a legitimate zero: a bit whose
// length is not estimated yet is 0, not an error.
export function parseDuration(
  input: string,
  maxSec: number = LIMITS.durationMaxSec,
): number | null {
  const trimmed = input.trim();
  if (trimmed === "") {
    return 0;
  }

  const match = DURATION.exec(trimmed);
  if (match === null) {
    return null;
  }

  const minutes = Number(match[1]);
  const seconds = match[2] === undefined ? 0 : Number(match[2]);
  const total = minutes * 60 + seconds;
  return total > maxSec ? null : total;
}

// 270 -> "4:30". Always mm:ss, never "0:04:30" — nothing in v1 runs longer
// than the two-hour cap, so an hours field would be a column of zeroes.
export function formatDuration(seconds: number): string {
  const minutes = Math.floor(seconds / 60);
  const rest = seconds % 60;
  return `${minutes}:${String(rest).padStart(2, "0")}`;
}

// Day and month for anything this year, plus the year when it is not — a
// version list that reads "12 Aug" for something written two years ago is a
// lie the reader has no way to catch. `exact` adds the time, for the one
// place it matters (a version's own header).
const sameYear = new Intl.DateTimeFormat(undefined, {
  day: "numeric",
  month: "short",
});
const otherYear = new Intl.DateTimeFormat(undefined, {
  day: "numeric",
  month: "short",
  year: "numeric",
});
const exactly = new Intl.DateTimeFormat(undefined, {
  day: "numeric",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

// timestampDate, never `new Date(Number(ts.seconds))`: a Timestamp is
// {seconds: bigint, nanos: number} and the naive form compiles, runs, and is
// wrong by a factor of 1000 — a 2026 date rendered as 1970.
export function formatWhen(ts: Timestamp | undefined, exact = false): string {
  if (ts === undefined) {
    return "—";
  }

  const date = timestampDate(ts);
  if (exact) {
    return exactly.format(date);
  }
  return date.getFullYear() === new Date().getFullYear()
    ? sameYear.format(date)
    : otherYear.format(date);
}

// Every mutating RPC carries an idempotency_key; v1 enforces it only on
// LogShow (spec §6.1), so this is a value the server records and ignores.
// crypto.randomUUID is secure-context only and throws over a plain
// http://192.168.x.x homelab address, which is exactly where this app gets
// debugged — and max_len 64 accepts the empty string.
export function newIdempotencyKey(): string {
  return globalThis.crypto?.randomUUID?.() ?? "";
}
