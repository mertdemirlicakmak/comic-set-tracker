import type { ReactNode } from "react";

// A native select in the house style. Native on purpose: the show form and
// the log flow both run on a phone, and the OS picker beats any styled
// dropdown one-handed. Options come in as children so a caller can use
// optgroups; <option> carries no testid — the select is the interactive
// element, and its value is the assertion surface.
export function SelectField({
  label,
  testId,
  value,
  onChange,
  error,
  hint,
  children,
}: {
  label: string;
  testId: string;
  value: string;
  onChange: (next: string) => void;
  error?: string;
  hint?: string;
  children: ReactNode;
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
      <select
        id={testId}
        data-testid={testId}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        // text-base below `sm` so iOS does not zoom on focus (see TextField).
        className={`mt-2 w-full rounded-md border bg-ink-900 px-3 py-2 text-base text-fog-100 focus:outline-none sm:text-sm ${border}`}
      >
        {children}
      </select>
      {hint !== undefined && (
        <p className="mt-1.5 font-mono text-[11px] text-fog-400">{hint}</p>
      )}
      {/* Bare <p>, no testid — the same open question TextField carries
          (STATE.md: decide at milestone 8 whether the convention covers
          non-interactive error text). */}
      {error !== undefined && error !== "" && (
        <p className="mt-1.5 text-xs text-alarm-400">{error}</p>
      )}
    </div>
  );
}
