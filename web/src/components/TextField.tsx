import { codePoints } from "../lib/validate";

interface TextFieldProps {
  label: string;
  testId: string;
  value: string;
  onChange: (next: string) => void;
  // The protovalidate max_len for this field. Drives the counter, which is
  // the whole point: the server's answer to an over-long body is a rejected
  // save after the writing is done.
  max: number;
  multiline?: boolean;
  rows?: number;
  error?: string;
  // Extra reading on the counter row — the body fields put the word count
  // and spoken-time estimate here (format.speechMeter). Display only.
  meter?: string;
}

// text-base below `sm`, not text-sm: iOS Safari zooms the whole page when a
// focused control's font-size is under 16px, which pushes the field's right
// edge (and this component's character counter) off-screen and makes the
// caret unfollowable while typing. 14px from `sm` up keeps §7.3's density
// everywhere the zoom cannot happen. Every text-entry control in the app
// carries this pair — do not "tidy" it back to a single size.
const base =
  "mt-2 w-full rounded-md border bg-ink-900 px-3 py-2 text-base text-fog-100 placeholder:text-fog-400/50 focus:outline-none sm:text-sm";

export function TextField({
  label,
  testId,
  value,
  onChange,
  max,
  multiline = false,
  rows = 12,
  error,
  meter,
}: TextFieldProps) {
  const used = codePoints(value);
  const over = used > max;
  const border = over
    ? "border-alarm-400/60 focus:border-alarm-400"
    : "border-ink-700 focus:border-tungsten-500";

  return (
    <div>
      <div className="flex items-baseline justify-between gap-3">
        <label
          htmlFor={testId}
          className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400"
        >
          {label}
        </label>
        <span
          className={`font-mono text-[10px] tabular-nums ${
            over ? "text-alarm-400" : "text-fog-400/70"
          }`}
        >
          {meter !== undefined && `${meter} · `}
          {used}/{max}
        </span>
      </div>

      {multiline ? (
        <textarea
          id={testId}
          data-testid={testId}
          value={value}
          rows={rows}
          spellCheck
          onChange={(event) => onChange(event.target.value)}
          className={`${base} ${border} font-mono leading-relaxed`}
        />
      ) : (
        <input
          id={testId}
          data-testid={testId}
          type="text"
          value={value}
          autoComplete="off"
          onChange={(event) => onChange(event.target.value)}
          className={`${base} ${border}`}
        />
      )}

      {error !== undefined && error !== "" && (
        <p className="mt-1.5 text-xs text-alarm-400">{error}</p>
      )}
    </div>
  );
}
