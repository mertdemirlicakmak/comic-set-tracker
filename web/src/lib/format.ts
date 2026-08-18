import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { LIMITS } from "./validate";

// Durations are typed the way a comic says them: "4:30" is four and a half
// minutes, and a bare "4" is four minutes, not four seconds. Seconds are what
// the wire carries (estimated_duration_sec), so parse in one place.
//
// "." and "," are separators too, because a phone has no colon: inputMode
// numeric/decimal puts a digits-only pad on screen with at most a decimal key
// — a comma in tr-TR, a full stop in en-US — and a runtime that can only be
// typed on a laptop is a runtime nobody enters. So "1.30" and "1,30" mean what
// "1:30" means. They are NOT decimal fractions, and a lone digit after the
// separator is the TENS of seconds: "1,5" is 1:50, not 90 seconds, and no
// trailing zero is owed (owner's call, 2026-08-18 — the field demanding
// "1,50" read as the bug still being there). The live echo reads it back
// while you type.
const DURATION = /^(\d{1,3})(?:[:.,]([0-5])(\d)?)?$/;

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
  const seconds =
    match[2] === undefined
      ? 0
      : Number(match[2]) * 10 + (match[3] === undefined ? 0 : Number(match[3]));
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

// "1," is a runtime mid-thought: the separator is typed, the seconds are
// not. This returns the shape the digits will land in — "1:__" — or null
// when no digit could finish the text (minutes already past the cap).
// Decision 51 promises this echo; without it the field turns red the moment
// the separator lands, which on a phone reads as "runtime still cannot be
// typed" (it did, for a week). One digit onward is no longer pending —
// "1,5" already parses as 1:50.
export function durationInProgress(
  input: string,
  maxSec: number = LIMITS.durationMaxSec,
): string | null {
  const match = /^(\d{1,3})[:.,]$/.exec(input.trim());
  if (match === null) {
    return null;
  }
  const minutes = Number(match[1]);
  if (minutes * 60 > maxSec) {
    return null;
  }
  return `${String(minutes)}:__`;
}

// A minute of stage time is about 75 words of body text — the owner's
// measured pace, not a universal constant. Display-only editor chrome, the
// same class as the character counter: never stored, never sent, so it is
// not §5's out-of-scope derived metrics.
const WORDS_PER_MINUTE = 75;

// "132 words · ~1:45" for the body's counter row, or null for an empty box.
// The estimate rounds to a quarter-minute grid: 75 words a minute is a gait,
// not a metronome, and "~1:42" would claim a precision the input lacks.
export function speechMeter(text: string): string | null {
  const words = text.split(/\s+/).filter((w) => w !== "").length;
  if (words === 0) {
    return null;
  }
  const seconds = Math.max(15, Math.round((words * 60) / WORDS_PER_MINUTE / 15) * 15);
  return `${String(words)} words · ~${formatDuration(seconds)}`;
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

// LogShow's key is min_len 1 in-schema — it is the one RPC the retry queue
// replays, and an empty key would turn every replay into a second log. So
// unlike newIdempotencyKey, this one may not fall back to "": over plain
// http it falls back to a timestamp-plus-noise string instead.
export function newLogIdempotencyKey(): string {
  const uuid = globalThis.crypto?.randomUUID?.();
  if (uuid !== undefined) {
    return uuid;
  }
  const noise = Math.random().toString(36).slice(2, 12);
  return `log-${Date.now().toString(36)}-${noise}`;
}

// Show dates are civil "YYYY-MM-DD" strings (spec §4.1) in the phone's local
// day — a 23:30 gig belongs to the evening it happened, which is exactly why
// the wire format is not a UTC timestamp.
export function todayCivilDate(): string {
  const now = new Date();
  const month = String(now.getMonth() + 1).padStart(2, "0");
  const day = String(now.getDate()).padStart(2, "0");
  return `${String(now.getFullYear())}-${month}-${day}`;
}

const civilSameYear = new Intl.DateTimeFormat(undefined, {
  weekday: "short",
  day: "numeric",
  month: "short",
});
const civilOtherYear = new Intl.DateTimeFormat(undefined, {
  weekday: "short",
  day: "numeric",
  month: "short",
  year: "numeric",
});

// "2026-08-14" -> "Fri 14 Aug" (year added when it is not this year, same
// rule as formatWhen). Parsed field-by-field into a LOCAL date on purpose:
// new Date("2026-08-14") is UTC midnight and shifts a show to the previous
// day for anyone west of Greenwich.
export function formatCivilDate(civil: string): string {
  const [year, month, day] = civil.split("-").map(Number);
  if (year === undefined || month === undefined || day === undefined) {
    return civil;
  }
  const date = new Date(year, month - 1, day);
  return date.getFullYear() === new Date().getFullYear()
    ? civilSameYear.format(date)
    : civilOtherYear.format(date);
}
