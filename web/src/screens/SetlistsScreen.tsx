import { Link, useSearchParams } from "react-router";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import { useSetlists } from "../lib/queries";
import { SetlistRow } from "./SetlistRow";

// Every set built, newest first. Templates are grouped by a filter rather
// than a separate screen: spec §4.1 says is_template means exactly one thing
// — excluded from the log flow's prefill and grouped separately here — and a
// second screen would imply it means more.
//
// The filter lives in the URL for the same reason the library's does: it
// survives a reload and pastes into a phone.
const KINDS = [
  { key: "all", label: "All", value: undefined },
  { key: "sets", label: "Sets", value: false },
  { key: "templates", label: "Templates", value: true },
] as const;

function kindFromParam(value: string | null) {
  return KINDS.find((kind) => kind.key === value) ?? KINDS[0];
}

export function SetlistsScreen() {
  const [params, setParams] = useSearchParams();
  const kind = kindFromParam(params.get("kind"));

  const setlists = useSetlists(kind.value);
  const rows = setlists.data?.pages.flatMap((page) => page.setlists) ?? [];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <div className="flex items-baseline gap-3">
          <h1 className="text-lg font-semibold text-fog-100">Setlists</h1>
          <p
            data-testid="setlists-result-count"
            className="font-mono text-[11px] tabular-nums text-fog-400"
          >
            {setlists.isPending
              ? "counting…"
              : setlists.isError
                ? "—"
                : `${String(rows.length)} ${rows.length === 1 ? "setlist" : "setlists"}${
                    setlists.hasNextPage ? " · more to load" : ""
                  }`}
          </p>
        </div>
        <Link
          data-testid="setlists-new-button"
          to="/setlists/new"
          className="rounded-md bg-tungsten-400 px-3 py-1.5 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
        >
          New setlist
        </Link>
      </div>

      <div className="flex flex-wrap gap-1.5">
        {KINDS.map((option) => (
          <button
            key={option.key}
            data-testid={`setlists-kind-filter-${option.key}`}
            type="button"
            aria-pressed={option.key === kind.key}
            onClick={() => {
              const next = new URLSearchParams(params);
              if (option.key === "all") {
                next.delete("kind");
              } else {
                next.set("kind", option.key);
              }
              // replace: switching a filter is not navigation.
              setParams(next, { replace: true });
            }}
            className={`rounded border px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider transition-colors ${
              option.key === kind.key
                ? "border-tungsten-500 bg-tungsten-500/10 text-tungsten-300"
                : "border-ink-700 text-fog-400 hover:border-tungsten-500 hover:text-tungsten-300"
            }`}
          >
            {option.label}
          </button>
        ))}
      </div>

      {setlists.isPending && <ListSkeleton />}

      {setlists.isError && (
        <ErrorNote
          error={setlists.error}
          screen="setlists"
          testId="setlists-error-panel"
          onRetry={() => void setlists.refetch()}
        />
      )}

      {setlists.isSuccess && rows.length === 0 && (
        <EmptyState
          headline={
            kind.key === "templates"
              ? "No templates yet."
              : "No setlists yet."
          }
          direction="A setlist is an order and a target length. Build one, then drag the bits into the shape you want to walk on with."
          action={
            <Link
              data-testid="setlists-empty-create-button"
              to="/setlists/new"
              className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
            >
              Build the first one
            </Link>
          }
        />
      )}

      {rows.length > 0 && (
        <ul className="-mx-3 divide-y divide-ink-800 border-y border-ink-800">
          {rows.map((setlist) => (
            <SetlistRow key={setlist.id} setlist={setlist} />
          ))}
        </ul>
      )}

      {setlists.hasNextPage && (
        <button
          data-testid="setlists-load-more-button"
          type="button"
          disabled={setlists.isFetchingNextPage}
          onClick={() => void setlists.fetchNextPage()}
          className="w-full rounded-md border border-ink-700 py-2 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300 disabled:opacity-50"
        >
          {setlists.isFetchingNextPage ? "Loading…" : "Load more"}
        </button>
      )}
    </div>
  );
}

function ListSkeleton() {
  return (
    <ul className="-mx-3 divide-y divide-ink-800 border-y border-ink-800">
      {[0, 1, 2].map((row) => (
        <li key={row} className="px-3 py-3.5">
          <div className="h-3 w-1/3 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
          <div className="mt-2 h-2.5 w-1/4 rounded bg-ink-800/70 animate-pulse motion-reduce:animate-none" />
        </li>
      ))}
    </ul>
  );
}
