// A civil date, "YYYY-MM-DD" (spec §4.1) — which is exactly what a native
// date input's value already is, in the phone's own calendar, with the OS
// picker for free. html's color-scheme: dark keeps the indicator visible.
export function DateField({
  label,
  testId,
  value,
  onChange,
  error,
}: {
  label: string;
  testId: string;
  value: string;
  onChange: (next: string) => void;
  error?: string;
}) {
  const border =
    error !== undefined && error !== ""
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
      <input
        id={testId}
        data-testid={testId}
        type="date"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        // text-base below `sm` so iOS does not zoom on focus (see TextField).
        className={`mt-2 block w-44 rounded-md border bg-ink-900 px-3 py-2 font-mono text-base tabular-nums text-fog-100 focus:outline-none sm:text-sm ${border}`}
      />
      {/* Bare <p>, matching TextField's inline error (see STATE.md). */}
      {error !== undefined && error !== "" && (
        <p className="mt-1.5 text-xs text-alarm-400">{error}</p>
      )}
    </div>
  );
}
