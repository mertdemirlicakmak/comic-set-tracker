import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import { BitStatus } from "../gen/setlist/v1/bit_pb";
import type { BitFilter } from "../lib/queries";
import { useBitList } from "../lib/queries";
import { BitRow } from "./BitRow";
import {
  LibraryFilters,
  paramFromStatus,
  statusFromParam,
} from "./LibraryFilters";

// The front door (spec §7.1). Everything a comic does starts by finding the
// bit, so the list is dense, the filters are visible, and writing a new one
// is the only loud control on the screen.
//
// The filter lives in the URL, not in state: a filtered library survives a
// reload, pastes into a phone, and comes back intact when the browser's back
// button returns from a bit.
export function LibraryScreen() {
  const [params, setParams] = useSearchParams();

  const status = statusFromParam(params.get("status"));
  const tagIds = params.getAll("tag");
  const includeArchived = params.get("archived") === "1";
  const filter: BitFilter = { status, tagIds, includeArchived };

  const active =
    (status === BitStatus.UNSPECIFIED ? 0 : 1) +
    tagIds.length +
    (includeArchived ? 1 : 0);

  // Opens itself when the URL arrives with a filter on it: an invisible
  // filter is how "where did my bit go?" starts.
  const [open, setOpen] = useState(active > 0);

  const bits = useBitList(filter);
  const rows = bits.data?.pages.flatMap((page) => page.bits) ?? [];

  // replace, not push: turning a filter on is not navigation, and a back
  // button that walks back through nine filter states is a trap.
  function update(mutate: (next: URLSearchParams) => void) {
    const next = new URLSearchParams(params);
    mutate(next);
    setParams(next, { replace: true });
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <div className="flex items-baseline gap-3">
          <h1 className="text-lg font-semibold text-fog-100">Library</h1>
          <p
            data-testid="library-result-count"
            className="font-mono text-[11px] tabular-nums text-fog-400"
          >
            {countLabel(bits.isPending, bits.isError, rows.length, bits.hasNextPage)}
          </p>
        </div>
        <Link
          data-testid="library-new-bit-button"
          to="/bits/new"
          className="rounded-md bg-tungsten-400 px-3 py-1.5 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
        >
          New bit
        </Link>
      </div>

      <LibraryFilters
        status={status}
        tagIds={tagIds}
        includeArchived={includeArchived}
        open={open}
        onOpenChange={setOpen}
        onStatusChange={(next) =>
          update((search) => {
            const key = paramFromStatus(next);
            if (key === "all") {
              search.delete("status");
            } else {
              search.set("status", key);
            }
          })
        }
        onToggleTag={(tagId) =>
          update((search) => {
            const current = search.getAll("tag");
            const next = current.includes(tagId)
              ? current.filter((id) => id !== tagId)
              : [...current, tagId];
            search.delete("tag");
            for (const id of next) {
              search.append("tag", id);
            }
          })
        }
        onClearTags={() => update((search) => search.delete("tag"))}
        onArchivedChange={(next) =>
          update((search) => {
            if (next) {
              search.set("archived", "1");
            } else {
              search.delete("archived");
            }
          })
        }
        onClearAll={() => setParams(new URLSearchParams(), { replace: true })}
      />

      {bits.isPending && <ListSkeleton />}

      {bits.isError && (
        <ErrorNote
          error={bits.error}
          screen="library"
          testId="library-error-panel"
          onRetry={() => void bits.refetch()}
        />
      )}

      {bits.isSuccess && rows.length === 0 && active === 0 && (
        <EmptyState
          headline="Nothing in the library yet."
          direction="A bit starts as a title and a few lines. Versions, tags and timings can come later."
          action={
            <Link
              data-testid="library-empty-create-button"
              to="/bits/new"
              className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
            >
              Write the first bit
            </Link>
          }
        />
      )}

      {bits.isSuccess && rows.length === 0 && active > 0 && (
        <EmptyState
          headline="Nothing matches those filters."
          direction="Clear them above, or widen the status. Archived bits are hidden unless you include them."
        />
      )}

      {rows.length > 0 && (
        <ul className="-mx-3 divide-y divide-ink-800 border-y border-ink-800">
          {rows.map((bit) => (
            <BitRow key={bit.id} bit={bit} />
          ))}
        </ul>
      )}

      {bits.hasNextPage && (
        <button
          data-testid="library-load-more-button"
          type="button"
          disabled={bits.isFetchingNextPage}
          onClick={() => void bits.fetchNextPage()}
          className="w-full rounded-md border border-ink-700 py-2 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300 disabled:opacity-50"
        >
          {bits.isFetchingNextPage ? "Loading…" : "Load more"}
        </button>
      )}
    </div>
  );
}

// The count says what is on screen, not what exists: ListBits is a keyset
// page and there is no total anywhere on the wire, so "24 bits" plus an
// honest "more to load" is the whole truth available.
function countLabel(
  pending: boolean,
  failed: boolean,
  shown: number,
  more: boolean,
): string {
  if (pending) {
    return "counting…";
  }
  if (failed) {
    return "—";
  }
  return `${String(shown)} ${shown === 1 ? "bit" : "bits"}${
    more ? " · more to load" : ""
  }`;
}

function ListSkeleton() {
  return (
    <ul className="-mx-3 divide-y divide-ink-800 border-y border-ink-800">
      {[0, 1, 2, 3].map((row) => (
        <li key={row} className="px-3 py-3.5">
          <div className="h-3 w-1/3 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
          <div className="mt-2 h-2.5 w-2/3 rounded bg-ink-800/70 animate-pulse motion-reduce:animate-none" />
        </li>
      ))}
    </ul>
  );
}
