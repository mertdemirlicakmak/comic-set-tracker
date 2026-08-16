import { Link } from "react-router";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import { todayCivilDate } from "../lib/format";
import { useSetlistOptions, useShows, useVenues } from "../lib/queries";
import { ShowRow } from "./ShowRow";

// Every show, newest date first (spec §7.1). No filters in v1 — the wire has
// them, this screen has not earned them yet.
export function ShowsScreen() {
  const shows = useShows();
  const venues = useVenues();
  const setlists = useSetlistOptions();
  const today = todayCivilDate();

  const rows = shows.data?.pages.flatMap((page) => page.shows) ?? [];
  const venueNames = new Map(
    (venues.data?.venues ?? []).map((venue) => [venue.id, venue.name]),
  );
  const setlistNames = new Map(
    (setlists.data?.setlists ?? []).map((setlist) => [setlist.id, setlist.name]),
  );

  return (
    <div className="max-w-3xl space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <div className="flex items-baseline gap-3">
          <h1 className="text-lg font-semibold text-fog-100">Shows</h1>
          <p
            data-testid="shows-result-count"
            className="font-mono text-[11px] tabular-nums text-fog-400"
          >
            {shows.isPending
              ? "counting…"
              : shows.isError
                ? "—"
                : `${String(rows.length)} ${rows.length === 1 ? "show" : "shows"}${
                    shows.hasNextPage ? " · more to load" : ""
                  }`}
          </p>
        </div>
        <div className="flex items-center gap-3">
          <Link
            data-testid="shows-venues-link"
            to="/venues"
            className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
          >
            Venues
          </Link>
          <Link
            data-testid="shows-new-button"
            to="/shows/new"
            className="rounded-md bg-tungsten-400 px-3 py-1.5 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
          >
            New show
          </Link>
        </div>
      </div>

      {shows.isPending && <ListSkeleton />}

      {shows.isError && (
        <ErrorNote
          error={shows.error}
          screen="shows"
          testId="shows-error-panel"
          onRetry={() => void shows.refetch()}
        />
      )}

      {shows.isSuccess && rows.length === 0 && (
        <EmptyState
          headline="Nothing on the books."
          direction="Create the show in the afternoon — venue, slot, room size — so the log at night is nothing but taps."
          action={
            <Link
              data-testid="shows-empty-create-button"
              to="/shows/new"
              className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
            >
              Put one on the books
            </Link>
          }
        />
      )}

      {rows.length > 0 && (
        <ul className="-mx-3 divide-y divide-ink-800 border-y border-ink-800">
          {rows.map((show) => (
            <ShowRow
              key={show.id}
              show={show}
              today={today}
              venueName={venueNames.get(show.venueId) ?? "…"}
              setlistName={
                show.setlistId === undefined
                  ? null
                  : (setlistNames.get(show.setlistId) ?? "…")
              }
            />
          ))}
        </ul>
      )}

      {shows.hasNextPage && (
        <button
          data-testid="shows-load-more-button"
          type="button"
          disabled={shows.isFetchingNextPage}
          onClick={() => void shows.fetchNextPage()}
          className="w-full rounded-md border border-ink-700 py-2 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300 disabled:opacity-50"
        >
          {shows.isFetchingNextPage ? "Loading…" : "Load more"}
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
          <div className="h-3 w-1/2 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
          <div className="mt-2 h-2.5 w-1/3 rounded bg-ink-800/70 animate-pulse motion-reduce:animate-none" />
        </li>
      ))}
    </ul>
  );
}
