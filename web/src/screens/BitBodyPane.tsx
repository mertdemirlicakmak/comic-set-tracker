import { formatWhen } from "../lib/format";
import { useBitPane } from "./BitDetailScreen";

// The current version's body, as written. Monospace and preserved
// whitespace, because a bit is typed with its beats on their own lines and
// reflowing it into prose destroys the timing the writing encodes.
export function BitBodyPane() {
  const { currentVersion } = useBitPane();
  const note = currentVersion.note ?? "";

  return (
    <article>
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <p className="font-mono text-[11px] tabular-nums text-fog-400">
          v{currentVersion.versionNumber} ·{" "}
          {formatWhen(currentVersion.createdAt, true)}
        </p>
        {note !== "" && (
          <p className="text-xs text-fog-200 italic">{note}</p>
        )}
      </div>

      {currentVersion.body === "" ? (
        <p className="mt-4 rounded-md border border-dashed border-ink-700 px-4 py-8 text-center text-xs text-fog-400">
          This version has no body. Use New version above to write one.
        </p>
      ) : (
        <pre className="mt-4 max-w-[78ch] font-mono text-[13px] leading-[1.7] whitespace-pre-wrap text-fog-100">
          {currentVersion.body}
        </pre>
      )}
    </article>
  );
}
