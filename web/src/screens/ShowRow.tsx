import { Link } from "react-router";
import type { Show } from "../gen/setlist/v1/show_pb";
import { formatCivilDate, formatDuration } from "../lib/format";
import { showTypeLabel } from "../lib/labels";

// One show, one row: when and where on the first line, what kind of slot and
// what the plan is on the second. Venue and setlist names are looked up by
// the screen — Show carries ids (spec §4.1), and the list would pay one
// lookup per row anyway.
export function ShowRow({
  show,
  today,
  venueName,
  setlistName,
}: {
  show: Show;
  today: string;
  venueName: string;
  setlistName: string | null;
}) {
  const isToday = show.date === today;

  return (
    <li>
      <Link
        data-testid={`shows-show-row-${show.id}`}
        to={`/shows/${show.id}`}
        className="group flex items-baseline gap-3 border-l-2 border-transparent py-3 pr-3 pl-3 transition-colors hover:border-tungsten-500 hover:bg-ink-900"
      >
        <div className="min-w-0 flex-1">
          <p className="truncate text-[15px] font-medium text-fog-100 transition-colors group-hover:text-tungsten-300">
            <span className="font-mono text-[13px] tabular-nums text-fog-200">
              {formatCivilDate(show.date)}
            </span>
            <span className="text-fog-400"> · </span>
            {venueName}
          </p>
          <p className="mt-0.5 truncate font-mono text-[11px] text-fog-400">
            {showTypeLabel(show.showType).toLowerCase()}
            {show.slotDurationSec > 0 &&
              ` · ${formatDuration(show.slotDurationSec)} slot`}
            {setlistName !== null
              ? ` · ${setlistName}`
              : " · no setlist attached"}
          </p>
        </div>
        {/* Whether the night was written down is the one thing this list is
            asked after the fact, and until Show.logged existed it could not
            answer — a logged set looked exactly like an unlogged one, which
            reads as "the log did not save". */}
        {show.logged && (
          <span className="inline-flex items-center rounded border border-ok-400/50 px-1.5 py-0.5 font-mono text-[10px] uppercase tracking-[0.18em] text-ok-400">
            logged
          </span>
        )}
        {isToday && !show.logged && (
          <span className="inline-flex items-center rounded border border-tungsten-500/50 px-1.5 py-0.5 font-mono text-[10px] uppercase tracking-[0.18em] text-tungsten-300">
            tonight
          </span>
        )}
      </Link>
    </li>
  );
}
