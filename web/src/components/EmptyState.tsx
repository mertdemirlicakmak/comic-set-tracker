import type { ReactNode } from "react";

// An empty screen is an invitation to act, not an apology. The headline says
// what is true, the direction says what to do about it, and the action — when
// there is one — carries its own testid, because only the caller knows which
// screen it is on.
export function EmptyState({
  headline,
  direction,
  action,
}: {
  headline: string;
  direction: string;
  action?: ReactNode;
}) {
  return (
    <div className="rounded-md border border-dashed border-ink-700 px-6 py-10 text-center">
      <p className="text-sm font-medium text-fog-200">{headline}</p>
      <p className="mx-auto mt-1.5 max-w-md text-xs leading-relaxed text-fog-400">
        {direction}
      </p>
      {action !== undefined && <div className="mt-5">{action}</div>}
    </div>
  );
}
