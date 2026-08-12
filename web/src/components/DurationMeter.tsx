import { formatDuration } from "../lib/format";

// The set's running time against the slot it has to fit. Both numbers come
// from the server (spec §4.3 — the frontend renders sums, it never produces
// them); the only arithmetic here is the difference between them, which is
// what a comic actually reads: not "18:30", but "you are 90 seconds long".
//
// A target of 0 means no target (setlist.proto), so there is nothing to be
// over or under and the meter is just the total.
export function DurationMeter({
  totalSec,
  targetSec,
  testId,
}: {
  totalSec: number;
  targetSec: number;
  testId: string;
}) {
  const untargeted = targetSec <= 0;
  const delta = totalSec - targetSec;
  const over = delta > 0;

  // Clamped so a wildly over-long set does not render a bar out of its box;
  // the number beside it is what carries the overrun.
  const fill = untargeted ? 0 : Math.min(100, (totalSec / targetSec) * 100);

  return (
    <div data-testid={testId}>
      <p className="font-mono text-sm tabular-nums">
        <span className={over ? "text-alarm-400" : "text-fog-100"}>
          {formatDuration(totalSec)}
        </span>
        {!untargeted && (
          <span className="text-fog-400"> / {formatDuration(targetSec)}</span>
        )}
      </p>

      {!untargeted && (
        <>
          <div className="mt-1.5 h-1 w-full overflow-hidden rounded-full bg-ink-800">
            <div
              className={`h-full rounded-full transition-[width] ${
                over ? "bg-alarm-400" : "bg-tungsten-400"
              }`}
              style={{ width: `${String(fill)}%` }}
            />
          </div>
          <p className="mt-1 font-mono text-[11px] tabular-nums text-fog-400">
            {delta === 0
              ? "exactly the slot"
              : `${formatDuration(Math.abs(delta))} ${over ? "over" : "under"}`}
          </p>
        </>
      )}

      {untargeted && (
        <p className="mt-1 font-mono text-[11px] text-fog-400">no target set</p>
      )}
    </div>
  );
}
