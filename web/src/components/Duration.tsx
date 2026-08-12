import { formatDuration } from "../lib/format";

// Runtime, in the mm:ss the setlist builder will add up. Zero is not "0:00":
// a bit whose length nobody has estimated yet has no number, and printing one
// would make it look measured. Tabular figures so a column of them lines up.
export function Duration({ seconds }: { seconds: number }) {
  if (seconds <= 0) {
    return <span className="font-mono text-xs text-fog-400">—</span>;
  }
  return (
    <span className="font-mono text-xs tabular-nums text-fog-200">
      {formatDuration(seconds)}
    </span>
  );
}
