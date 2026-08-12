import { Code } from "@connectrpc/connect";
import { useEffect } from "react";
import { Link, useSearchParams } from "react-router";
import { ErrorNote } from "../components/ErrorNote";
import type { DiffHunk } from "../gen/setlist/v1/bit_pb";
import { DiffLineType } from "../gen/setlist/v1/bit_pb";
import { hasCode } from "../lib/errors";
import { formatWhen } from "../lib/format";
import { useBitDiff, useBitVersions } from "../lib/queries";
import { useBitPane } from "./BitDetailScreen";

// What changed between two versions, server-computed (spec §6.2). The pair is
// in the URL because a diff is the thing a comic pastes to themselves at
// 2am — and because DiffBitVersionsResponse carries only hunks, this pane
// runs a second query for the version list so it can name v4 → v7 and count
// the lines it is not showing.
export function BitDiffPane() {
  const { bit } = useBitPane();
  const [params, setParams] = useSearchParams();
  const from = params.get("from") ?? "";
  const to = params.get("to") ?? "";

  const versions = useBitVersions(bit.id);
  const rows = versions.data?.bitVersions ?? [];
  const newest = rows[0]?.id ?? "";
  const previous = rows[1]?.id ?? newest;

  // A bare /bits/:id/diff seeds itself from the two newest versions rather
  // than showing an empty screen with a form on it. replace, so the back
  // button leaves the diff instead of stepping through the seeding.
  useEffect(() => {
    if (newest === "" || (from !== "" && to !== "")) {
      return;
    }
    const next = new URLSearchParams(params);
    next.set("from", previous);
    next.set("to", newest);
    setParams(next, { replace: true });
  }, [from, to, newest, previous, params, setParams]);

  const diff = useBitDiff(bit.id, from, to);

  const byId = new Map(rows.map((version) => [version.id, version]));
  const fromVersion = byId.get(from);
  const toVersion = byId.get(to);

  if (versions.isError) {
    return (
      <ErrorNote
        error={versions.error}
        screen="bit"
        testId="bit-diff-versions-error"
        onRetry={() => void versions.refetch()}
      />
    );
  }

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <p className="font-mono text-xs text-fog-400">
          <span className="text-del-400">
            v{fromVersion?.versionNumber ?? "?"}
          </span>
          {fromVersion !== undefined && (
            <span className="text-fog-400">
              {" "}
              {formatWhen(fromVersion.createdAt)}
            </span>
          )}
          <span className="px-2">→</span>
          <span className="text-add-400">
            v{toVersion?.versionNumber ?? "?"}
          </span>
          {toVersion !== undefined && (
            <span className="text-fog-400">
              {" "}
              {formatWhen(toVersion.createdAt)}
            </span>
          )}
        </p>

        <div className="flex items-center gap-2">
          <button
            data-testid="bit-diff-swap-button"
            type="button"
            disabled={from === "" || to === ""}
            onClick={() => {
              const next = new URLSearchParams(params);
              next.set("from", to);
              next.set("to", from);
              setParams(next, { replace: true });
            }}
            className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300 disabled:opacity-50"
          >
            Swap
          </button>
          <Link
            data-testid="bit-diff-reset-link"
            to={`/bits/${bit.id}/diff`}
            className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
          >
            Newest two
          </Link>
        </div>
      </div>

      <div className="mt-3">
        <DiffBody
          pending={diff.isPending || versions.isPending}
          error={diff.error}
          hunks={diff.data?.hunks}
          fromBody={fromVersion?.body ?? ""}
          bitId={bit.id}
        />
      </div>
    </div>
  );
}

function DiffBody({
  pending,
  error,
  hunks,
  fromBody,
  bitId,
}: {
  pending: boolean;
  error: unknown;
  hunks: DiffHunk[] | undefined;
  fromBody: string;
  bitId: string;
}) {
  if (error !== null && error !== undefined) {
    // A diff that names a version this bit does not have is a stale link,
    // not a form to correct: there is nothing on this screen to fix. Say what
    // happened and offer the way back.
    if (hasCode(error, Code.NotFound) || hasCode(error, Code.InvalidArgument)) {
      return (
        <div className="rounded-md border border-ink-700 px-4 py-6 text-center">
          <p className="text-sm text-fog-200">
            That comparison points at a version this bit does not have.
          </p>
          <p className="mx-auto mt-1.5 max-w-md text-xs leading-relaxed text-fog-400">
            The link is probably older than the bit. Pick a pair from the
            versions tab, or start from the newest two.
          </p>
          <Link
            data-testid="bit-diff-stale-link"
            to={`/bits/${bitId}/versions`}
            className="mt-4 inline-block rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-200 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
          >
            Open versions
          </Link>
        </div>
      );
    }
    return <ErrorNote error={error} screen="bit" testId="bit-diff-error" />;
  }

  if (pending || hunks === undefined) {
    return (
      <div className="h-40 rounded-md bg-ink-900 animate-pulse motion-reduce:animate-none" />
    );
  }

  if (hunks.length === 0) {
    return (
      <p className="rounded-md border border-dashed border-ink-700 px-4 py-8 text-center text-xs text-fog-400">
        No changes. These two versions read the same, line for line.
      </p>
    );
  }

  const rows = diffRows(hunks, countLines(fromBody));

  return (
    <div className="overflow-x-auto rounded-md border border-ink-700">
      <div className="min-w-[24rem] font-mono text-[13px] leading-[1.6]">
        {rows.map((row, index) =>
          row.kind === "gap" ? (
            <p
              key={index}
              className="border-y border-ink-800 bg-ink-900 px-3 py-1 text-center text-[11px] text-fog-400"
            >
              ⋯ {row.count} {row.count === 1 ? "line" : "lines"} unchanged
            </p>
          ) : (
            <div
              key={index}
              className={`grid grid-cols-[2.75rem_2.75rem_1.25rem_1fr] ${fill[row.type]}`}
            >
              <span className="px-1.5 text-right text-[11px] tabular-nums text-fog-400/70 select-none">
                {row.from ?? ""}
              </span>
              <span className="px-1.5 text-right text-[11px] tabular-nums text-fog-400/70 select-none">
                {row.to ?? ""}
              </span>
              {/* The glyph, not just the colour: the diff has to survive
                  greyscale printing and colour blindness. */}
              <span
                aria-hidden
                className={`text-center select-none ${ink[row.type]}`}
              >
                {marker[row.type]}
              </span>
              <span
                className={`pr-3 break-words whitespace-pre-wrap ${ink[row.type]}`}
              >
                {row.text}
              </span>
            </div>
          ),
        )}
      </div>
    </div>
  );
}

const fill: Record<DiffLineType, string> = {
  [DiffLineType.UNSPECIFIED]: "",
  [DiffLineType.CONTEXT]: "",
  [DiffLineType.ADDED]: "bg-add-400/10",
  [DiffLineType.REMOVED]: "bg-del-400/10",
};

const ink: Record<DiffLineType, string> = {
  [DiffLineType.UNSPECIFIED]: "text-fog-200",
  [DiffLineType.CONTEXT]: "text-fog-200",
  [DiffLineType.ADDED]: "text-add-400",
  [DiffLineType.REMOVED]: "text-del-400",
};

const marker: Record<DiffLineType, string> = {
  [DiffLineType.UNSPECIFIED]: " ",
  [DiffLineType.CONTEXT]: " ",
  [DiffLineType.ADDED]: "+",
  [DiffLineType.REMOVED]: "−",
};

type DiffRow =
  | { kind: "gap"; count: number }
  | {
      kind: "line";
      type: DiffLineType;
      text: string;
      from: number | null;
      to: number | null;
    };

// Gutter numbers and gap rows come from ONE pair of running counters seeded
// at line 1, with no special case for the first hunk. That is what covers the
// LEADING gap: a diff whose first hunk starts at line 12 has to say so, or it
// silently claims to open at the top of the bit.
function diffRows(hunks: DiffHunk[], fromLines: number): DiffRow[] {
  const rows: DiffRow[] = [];
  let f = 1;
  let t = 1;

  for (const hunk of hunks) {
    if (hunk.fromStartLine > f) {
      rows.push({ kind: "gap", count: hunk.fromStartLine - f });
    }
    f = hunk.fromStartLine;
    t = hunk.toStartLine;

    for (const line of hunk.lines) {
      switch (line.type) {
        case DiffLineType.ADDED:
          rows.push({
            kind: "line",
            type: line.type,
            text: line.text,
            from: null,
            to: t,
          });
          t += 1;
          break;
        case DiffLineType.REMOVED:
          rows.push({
            kind: "line",
            type: line.type,
            text: line.text,
            from: f,
            to: null,
          });
          f += 1;
          break;
        // CONTEXT, and an UNSPECIFIED that should never arrive: both advance
        // both sides, which is the reading that cannot corrupt the gutters.
        default:
          rows.push({
            kind: "line",
            type: line.type,
            text: line.text,
            from: f,
            to: t,
          });
          f += 1;
          t += 1;
      }
    }
  }

  const trailing = fromLines - (f - 1);
  if (trailing > 0) {
    rows.push({ kind: "gap", count: trailing });
  }
  return rows;
}

// Mirrors internal/diff's splitLines exactly: "" is zero lines and a single
// trailing newline terminates the last line rather than starting an empty
// one. A plain split("\n") would over-count by one on every body that ends
// with a newline, and the trailing gap row would claim a line that is not
// there.
function countLines(body: string): number {
  if (body === "") {
    return 0;
  }
  const trimmed = body.endsWith("\n") ? body.slice(0, -1) : body;
  return trimmed.split("\n").length;
}
