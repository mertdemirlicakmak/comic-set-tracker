import { useState } from "react";
import { useNavigate } from "react-router";
import { ErrorNote } from "../components/ErrorNote";
import { formatWhen } from "../lib/format";
import { useBitVersions } from "../lib/queries";
import { useBitPane } from "./BitDetailScreen";

// The history, newest first, and the place a comparison is chosen. Two radio
// columns rather than two dropdowns: picking a pair out of a list is one
// glance and two taps, and the list is the thing being picked from.
export function BitVersionsPane() {
  const { bit, currentVersion } = useBitPane();
  const versions = useBitVersions(bit.id);
  const navigate = useNavigate();

  const rows = versions.data?.bitVersions ?? [];
  // Null means "not chosen yet", so the default follows the data instead of
  // being written into state by an effect that could run before it lands.
  // Newest against the one before it is the comparison anyone opening this
  // pane wants.
  const [from, setFrom] = useState<string | null>(null);
  const [to, setTo] = useState<string | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);

  const newest = rows[0]?.id ?? "";
  const fromId = from ?? rows[1]?.id ?? newest;
  const toId = to ?? newest;

  if (versions.isPending) {
    return (
      <div className="h-32 rounded-md bg-ink-900 animate-pulse motion-reduce:animate-none" />
    );
  }

  if (versions.isError) {
    return (
      <ErrorNote
        error={versions.error}
        screen="bit"
        testId="bit-versions-error"
        onRetry={() => void versions.refetch()}
      />
    );
  }

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400">
          {rows.length === 1
            ? "One version"
            : `${String(rows.length)} versions`}
        </p>
        <button
          data-testid="bit-diff-compare-button"
          type="button"
          disabled={fromId === "" || toId === ""}
          onClick={() =>
            navigate(
              `/bits/${bit.id}/diff?from=${encodeURIComponent(fromId)}&to=${encodeURIComponent(toId)}`,
            )
          }
          className="rounded border border-tungsten-500/50 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-tungsten-300 transition-colors hover:border-tungsten-400 disabled:opacity-50"
        >
          Compare
        </button>
      </div>

      <div className="mt-3 grid grid-cols-[1.75rem_1.75rem_1fr] items-center border-b border-ink-700 pb-1.5">
        <p className="text-center font-mono text-[10px] uppercase tracking-wider text-fog-400">
          fr
        </p>
        <p className="text-center font-mono text-[10px] uppercase tracking-wider text-fog-400">
          to
        </p>
        <p className="pl-2 font-mono text-[10px] uppercase tracking-wider text-fog-400">
          version
        </p>
      </div>

      <ul className="divide-y divide-ink-800">
        {rows.map((version) => {
          const open = openId === version.id;
          const note = version.note ?? "";
          return (
            <li key={version.id}>
              <div className="grid grid-cols-[1.75rem_1.75rem_1fr] items-center">
                <input
                  data-testid={`bit-version-from-${version.versionNumber}`}
                  type="radio"
                  name="diff-from"
                  aria-label={`Compare from v${String(version.versionNumber)}`}
                  checked={fromId === version.id}
                  onChange={() => setFrom(version.id)}
                  className="mx-auto size-3.5 accent-del-400"
                />
                <input
                  data-testid={`bit-version-to-${version.versionNumber}`}
                  type="radio"
                  name="diff-to"
                  aria-label={`Compare to v${String(version.versionNumber)}`}
                  checked={toId === version.id}
                  onChange={() => setTo(version.id)}
                  className="mx-auto size-3.5 accent-add-400"
                />
                <button
                  data-testid={`bit-version-row-${version.versionNumber}`}
                  type="button"
                  aria-expanded={open}
                  onClick={() => setOpenId(open ? null : version.id)}
                  className="flex w-full min-w-0 items-baseline gap-2 py-2.5 pl-2 text-left transition-colors hover:text-tungsten-300"
                >
                  <span className="font-mono text-xs tabular-nums text-fog-100">
                    v{version.versionNumber}
                  </span>
                  <span className="font-mono text-[11px] text-fog-400">
                    {formatWhen(version.createdAt)}
                  </span>
                  {version.id === currentVersion.id && (
                    <span className="rounded border border-tungsten-500/50 px-1 py-px font-mono text-[10px] uppercase tracking-[0.18em] text-tungsten-300">
                      current
                    </span>
                  )}
                  {note !== "" && (
                    <span className="min-w-0 truncate text-xs text-fog-400 italic">
                      {note}
                    </span>
                  )}
                  <span
                    aria-hidden
                    className="ml-auto pl-2 font-mono text-[11px] text-fog-400"
                  >
                    {open ? "−" : "+"}
                  </span>
                </button>
              </div>

              {open && (
                <pre className="mb-3 max-h-96 overflow-y-auto rounded-md bg-ink-900 px-3 py-2.5 font-mono text-[13px] leading-[1.7] whitespace-pre-wrap text-fog-200">
                  {version.body === "" ? "(empty)" : version.body}
                </pre>
              )}
            </li>
          );
        })}
      </ul>

      {rows.length === 1 && (
        <p className="mt-3 font-mono text-[11px] text-fog-400">
          One version so far. Comparing it with itself reports no changes,
          which is the honest answer.
        </p>
      )}

      {/* A list that silently stops at the cap is a bug report waiting to
          happen: 200 is the protovalidate maximum for one page. */}
      {versions.data.nextPageToken !== "" && (
        <p className="mt-3 font-mono text-[11px] text-fog-400">
          Showing the 200 most recent versions.
        </p>
      )}
    </div>
  );
}
