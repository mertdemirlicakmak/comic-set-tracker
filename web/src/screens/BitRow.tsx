import { Link } from "react-router";
import { Duration } from "../components/Duration";
import { StatusChip } from "../components/StatusChip";
import { TagChips } from "../components/TagChips";
import type { Bit } from "../gen/setlist/v1/bit_pb";

// One bit, one row: title, premise as the subtitle (spec §7.1), runtime and
// status on the right, tags underneath.
//
// Deliberately NO version count. Bit does not carry one and ListBitsResponse
// is a repeated Bit, so a "v3" here would cost either a query per row or a
// proto field. The number belongs on the detail screen, where one GetBit
// already answers it.
export function BitRow({ bit }: { bit: Bit }) {
  const premise = bit.premise ?? "";

  return (
    <li>
      <Link
        data-testid={`library-bit-row-${bit.id}`}
        to={`/bits/${bit.id}`}
        className="group grid gap-x-6 gap-y-2 border-l-2 border-transparent py-3 pr-3 pl-3 transition-colors hover:border-tungsten-500 hover:bg-ink-900 sm:grid-cols-[1fr_auto] sm:items-start"
      >
        <div className="min-w-0">
          <p className="truncate text-[15px] font-medium text-fog-100 transition-colors group-hover:text-tungsten-300">
            {bit.title}
          </p>
          {premise !== "" && (
            <p className="mt-0.5 line-clamp-2 text-xs leading-relaxed text-fog-400">
              {premise}
            </p>
          )}
          {bit.tags.length > 0 && (
            <div className="mt-1.5">
              <TagChips tags={bit.tags} />
            </div>
          )}
        </div>

        <div className="flex items-center gap-3 sm:justify-end">
          <Duration seconds={bit.estimatedDurationSec} />
          <StatusChip
            status={bit.status}
            archived={bit.archivedAt !== undefined}
          />
        </div>
      </Link>
    </li>
  );
}
