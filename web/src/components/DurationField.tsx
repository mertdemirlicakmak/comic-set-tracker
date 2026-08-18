import {
  durationInProgress,
  formatDuration,
  parseDuration,
} from "../lib/format";
import { LIMITS } from "../lib/validate";

interface DurationFieldProps {
  testId: string;
  // The raw text, not seconds: the box has to hold "4:" while it is being
  // typed. The form parses it with parseDuration when it submits, which is
  // also where `error` comes from.
  value: string;
  onChange: (next: string) => void;
  error?: string;
  // A bit's runtime and a setlist's slot are the same control with different
  // words and a different cap (7200 vs 21600), so both are props rather than
  // two near-identical components.
  label?: string;
  hint?: string;
  maxSec?: number;
}

// Estimated runtime, or a setlist's slot. The format hint lives here rather
// than being re-explained by each form.
export function DurationField({
  testId,
  value,
  onChange,
  error,
  label = "Runtime",
  hint = "mm:ss — 1:30, 1.30 and 1,30 all work, up to 120:00",
  maxSec = LIMITS.durationMaxSec,
}: DurationFieldProps) {
  const parsed = parseDuration(value, maxSec);
  // Half-typed is not wrong: "1," echoes as 1:__ (decision 51) and keeps a
  // calm border — the alarm state is for text no further digit can save.
  const pending = parsed === null ? durationInProgress(value, maxSec) : null;
  const bad = parsed === null && pending === null;
  const border = bad
    ? "border-alarm-400/60 focus:border-alarm-400"
    : "border-ink-700 focus:border-tungsten-500";

  return (
    <div>
      <label
        htmlFor={testId}
        className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400"
      >
        {label}
      </label>
      <div className="mt-2 flex items-center gap-3">
        <input
          id={testId}
          data-testid={testId}
          type="text"
          // decimal, not numeric: the numeric pad on a phone is digits and
          // nothing else, so a runtime could not be typed at all — no colon,
          // no way to say 1:30. The decimal pad adds the one separator key
          // this locale has, and parseDuration accepts both "." and ",".
          inputMode="decimal"
          value={value}
          placeholder="4:30"
          autoComplete="off"
          onChange={(event) => onChange(event.target.value)}
          // text-base below `sm` so iOS does not zoom on focus (see TextField).
          className={`w-24 rounded-md border bg-ink-900 px-3 py-2 text-center font-mono text-base tabular-nums text-fog-100 placeholder:text-fog-400/50 focus:outline-none sm:text-sm ${border}`}
        />
        <p className="font-mono text-[11px] text-fog-400">
          {parsed !== null ? echo(parsed) : (pending ?? hint)}
        </p>
      </div>

      {error !== undefined && error !== "" && (
        <p className="mt-1.5 text-xs text-alarm-400">{error}</p>
      )}
    </div>
  );
}

// Echoes what the typed text actually means: "4" reads back as 4:00, so the
// bare-number shorthand is discovered rather than documented. Zero is not
// timed yet, not a zero-second slot.
function echo(seconds: number): string {
  return seconds === 0 ? "not timed yet" : formatDuration(seconds);
}
