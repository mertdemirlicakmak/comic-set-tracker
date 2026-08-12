import { Link } from "react-router";
import { Duration } from "../components/Duration";
import type { Setlist } from "../gen/setlist/v1/setlist_pb";
import { formatDuration } from "../lib/format";

// One setlist, one row: name, how many bits and how long, and whether it fits
// the target. The count and the total both come off the items the server
// already sent with the row — Setlist carries no count field, so populating
// items IS how the list answers "how big is this".
export function SetlistRow({ setlist }: { setlist: Setlist }) {
  const count = setlist.items.length;
  const target = setlist.targetDurationSec;
  const over = target > 0 && setlist.estimatedDurationSec > target;
  const archived = setlist.items.filter(
    (item) => item.bit?.archivedAt !== undefined,
  ).length;

  return (
    <li>
      <Link
        data-testid={`setlists-setlist-row-${setlist.id}`}
        to={`/setlists/${setlist.id}`}
        className="group grid gap-x-6 gap-y-2 border-l-2 border-transparent py-3 pr-3 pl-3 transition-colors hover:border-tungsten-500 hover:bg-ink-900 sm:grid-cols-[1fr_auto] sm:items-start"
      >
        <div className="min-w-0">
          <p className="truncate text-[15px] font-medium text-fog-100 transition-colors group-hover:text-tungsten-300">
            {setlist.name}
          </p>
          <p className="mt-0.5 font-mono text-[11px] text-fog-400">
            {count === 0 ? "empty" : `${String(count)} bit${count === 1 ? "" : "s"}`}
            {target > 0 && ` · target ${formatDuration(target)}`}
            {/* Spec §4.1: an archived bit stays on the setlist and still
                counts. Saying so in the list stops it reading as a wrong
                total. */}
            {archived > 0 && ` · ${String(archived)} archived`}
          </p>
        </div>

        <div className="flex items-center gap-3 sm:justify-end">
          {setlist.isTemplate && (
            <span className="inline-flex items-center rounded border border-ink-700 px-1.5 py-0.5 font-mono text-[10px] uppercase tracking-[0.18em] text-fog-400">
              template
            </span>
          )}
          {over ? (
            <span className="font-mono text-xs tabular-nums text-alarm-400">
              {formatDuration(setlist.estimatedDurationSec)}
            </span>
          ) : (
            <Duration seconds={setlist.estimatedDurationSec} />
          )}
        </div>
      </Link>
    </li>
  );
}
