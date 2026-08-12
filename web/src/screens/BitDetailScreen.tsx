import { Code } from "@connectrpc/connect";
import { useState } from "react";
import { Link, NavLink, Outlet, useOutletContext, useParams } from "react-router";
import { Duration } from "../components/Duration";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import { StatusChip } from "../components/StatusChip";
import { TagChips } from "../components/TagChips";
import type { Bit, BitVersion } from "../gen/setlist/v1/bit_pb";
import { hasCode } from "../lib/errors";
import { formatWhen } from "../lib/format";
import { useArchiveBit, useBit } from "../lib/queries";

// The three panes below the header are nested routes, and they need the bit
// this screen already loaded. Handing it down the outlet is what guarantees
// no pane ever renders against a half-loaded bit — the branch below returns
// before <Outlet /> exists.
export interface BitPaneContext {
  bit: Bit;
  currentVersion: BitVersion;
}

export function useBitPane(): BitPaneContext {
  return useOutletContext<BitPaneContext>();
}

// Everything about one bit: what it is, what it currently says, and the two
// things you can do to it. Editing metadata and writing a new version are
// separate acts on separate screens — a version is a snapshot of the body and
// nothing else (spec §4.1) — so this screen commits nothing itself except
// archival.
export function BitDetailScreen() {
  const { bitId = "" } = useParams();
  const bit = useBit(bitId);

  if (bit.isPending) {
    return <DetailSkeleton />;
  }

  if (bit.isError) {
    if (hasCode(bit.error, Code.NotFound)) {
      return (
        <EmptyState
          headline="No bit with that id."
          direction="It was archived out of an old link, or the address is a typo. The library has everything that exists."
          action={
            <Link
              data-testid="bit-not-found-link"
              to="/bits"
              className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
            >
              Open the library
            </Link>
          }
        />
      );
    }
    return (
      <ErrorNote
        error={bit.error}
        screen="bit"
        testId="bit-error-panel"
        onRetry={() => void bit.refetch()}
      />
    );
  }

  const { bit: loaded, currentVersion } = bit.data;
  if (loaded === undefined || currentVersion === undefined) {
    // GetBit always sets both (spec §6.6). Saying so plainly beats rendering
    // a screen with blanks where the material should be.
    return (
      <p className="rounded-md border border-alarm-400/40 bg-alarm-400/[0.07] px-3 py-2.5 text-xs text-fog-200">
        The server returned a bit with no current version. That is a fault on
        the server, not something to retry.
      </p>
    );
  }

  return (
    <div className="space-y-5">
      <Link
        data-testid="bit-back-link"
        to="/bits"
        className="inline-block font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
      >
        ← Library
      </Link>

      <BitHeader bit={loaded} currentVersion={currentVersion} />

      <nav className="flex items-center gap-1 border-b border-ink-700">
        <Tab to={`/bits/${loaded.id}`} end testId="bit-tab-body" label="Body" />
        <Tab
          to={`/bits/${loaded.id}/versions`}
          testId="bit-tab-versions"
          label={`Versions ${String(currentVersion.versionNumber)}`}
        />
        <Tab
          to={`/bits/${loaded.id}/diff`}
          testId="bit-tab-diff"
          label="Diff"
        />
      </nav>

      <Outlet context={{ bit: loaded, currentVersion } satisfies BitPaneContext} />
    </div>
  );
}

function BitHeader({ bit, currentVersion }: BitPaneContext) {
  const archive = useArchiveBit(bit.id);
  const [confirming, setConfirming] = useState(false);
  const premise = bit.premise ?? "";
  const archived = bit.archivedAt !== undefined;

  return (
    <header>
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
        <div className="min-w-0">
          <h1 className="text-xl leading-tight font-semibold text-fog-100">
            {bit.title}
          </h1>
          {premise !== "" && (
            <p className="mt-1.5 max-w-[60ch] text-sm leading-relaxed text-fog-400">
              {premise}
            </p>
          )}
        </div>
        <div className="flex items-center gap-3">
          <Duration seconds={bit.estimatedDurationSec} />
          <StatusChip status={bit.status} archived={archived} />
        </div>
      </div>

      {/* The version number IS the count: bit_versions is unique per
          (bit_id, version_number) and nothing deletes rows, so v7 means seven
          of them and no second query is needed to say so. */}
      <p className="mt-3 font-mono text-[11px] text-fog-400">
        <span className="tabular-nums">v{currentVersion.versionNumber}</span>
        {" · written "}
        {formatWhen(currentVersion.createdAt)}
        {" · added "}
        {formatWhen(bit.createdAt)}
        {archived && ` · archived ${formatWhen(bit.archivedAt)}`}
      </p>

      {bit.tags.length > 0 && (
        <div className="mt-2">
          <TagChips tags={bit.tags} />
        </div>
      )}

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <Link
          data-testid="bit-edit-link"
          to={`/bits/${bit.id}/edit`}
          className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-200 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
        >
          Edit
        </Link>
        <Link
          data-testid="bit-revise-link"
          to={`/bits/${bit.id}/revise`}
          className="rounded border border-tungsten-500/50 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-tungsten-300 transition-colors hover:border-tungsten-400"
        >
          New version
        </Link>

        {archived ? (
          // No UnarchiveBit exists in v1, so there is no control to offer —
          // only the fact, stated where the button used to be.
          <p className="font-mono text-[11px] text-fog-400">
            Archived — v1 has no way to bring it back.
          </p>
        ) : (
          !confirming && (
            <button
              data-testid="bit-archive-button"
              type="button"
              onClick={() => setConfirming(true)}
              className="ml-auto rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-alarm-400/60 hover:text-alarm-400"
            >
              Archive
            </button>
          )
        )}
      </div>

      {/* Inline, never window.confirm: a native dialog is invisible to the
          DOM, so nothing can test it and nothing can style the one sentence
          that matters here. */}
      {confirming && !archived && (
        <div className="mt-3 rounded-md border border-alarm-400/40 bg-alarm-400/[0.07] px-3 py-2.5">
          <p className="max-w-[60ch] text-xs leading-relaxed text-fog-200">
            Archiving hides this bit from the library. It stays on any setlist
            it is already on, and it stays editable — but v1 has no way to
            bring it back into the library.
          </p>
          <div className="mt-2.5 flex items-center gap-2">
            <button
              data-testid="bit-archive-confirm-button"
              type="button"
              disabled={archive.isPending}
              onClick={() => archive.mutate()}
              className="rounded bg-alarm-400 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider font-semibold text-ink-950 transition-opacity hover:opacity-90 disabled:opacity-50"
            >
              {archive.isPending ? "Archiving…" : "Archive it"}
            </button>
            <button
              data-testid="bit-archive-cancel-button"
              type="button"
              onClick={() => setConfirming(false)}
              className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
            >
              Keep it
            </button>
          </div>

          {/* No retry button here: pressing "Archive it" again IS the retry,
              and a second bit-error-retry-button on one screen would make the
              testid ambiguous. */}
          {archive.isError && (
            <div className="mt-2.5">
              <ErrorNote
                error={archive.error}
                screen="bit"
                testId="bit-archive-error"
              />
            </div>
          )}
        </div>
      )}
    </header>
  );
}

function Tab({
  to,
  end = false,
  testId,
  label,
}: {
  to: string;
  end?: boolean;
  testId: string;
  label: string;
}) {
  return (
    <NavLink
      data-testid={testId}
      to={to}
      end={end}
      className={({ isActive }) =>
        `-mb-px border-b-2 px-3 py-2 font-mono text-[11px] uppercase tracking-wider transition-colors ${
          isActive
            ? "border-tungsten-400 text-tungsten-300"
            : "border-transparent text-fog-400 hover:text-fog-200"
        }`
      }
    >
      {label}
    </NavLink>
  );
}

function DetailSkeleton() {
  return (
    <div className="space-y-4">
      <div className="h-3 w-20 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
      <div className="h-5 w-1/2 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
      <div className="h-3 w-2/3 rounded bg-ink-800/70 animate-pulse motion-reduce:animate-none" />
      <div className="h-40 rounded bg-ink-900 animate-pulse motion-reduce:animate-none" />
    </div>
  );
}
