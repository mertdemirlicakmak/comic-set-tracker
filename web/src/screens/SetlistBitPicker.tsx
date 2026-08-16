import { useState } from "react";
import { Duration } from "../components/Duration";
import { ErrorNote } from "../components/ErrorNote";
import type { Bit } from "../gen/setlist/v1/bit_pb";
import { usePickerBits } from "../lib/queries";

// Where bits come from. Archived bits are absent by contract — ArchiveBit
// hides a bit from the library AND from the builder's picker (spec §4.1) —
// and bits already on the set are filtered out here, because a bit appears at
// most once per setlist.
//
// The search is client-side over the loaded page: ListBits has no title
// filter on the wire, and inventing one would be a proto change for a screen
// that can hold its whole vocabulary in memory. The cap is stated rather than
// hidden.
export function SetlistBitPicker({
  excluded,
  full,
  onAdd,
}: {
  excluded: Set<string>;
  full: boolean;
  onAdd: (bit: Bit) => void;
}) {
  const [search, setSearch] = useState("");
  const bits = usePickerBits();

  const query = search.trim().toLowerCase();
  const available = (bits.data?.bits ?? []).filter(
    (bit) => !excluded.has(bit.id),
  );
  const matches = available.filter(
    (bit) =>
      query === "" ||
      bit.title.toLowerCase().includes(query) ||
      (bit.premise ?? "").toLowerCase().includes(query),
  );

  return (
    <section className="rounded-md border border-ink-700 bg-ink-900">
      <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-ink-800 px-3 py-2">
        <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400">
          Add a bit
        </p>
        <p className="font-mono text-[11px] tabular-nums text-fog-400">
          {matches.length} available
        </p>
      </div>

      <div className="px-3 py-3">
        <input
          data-testid="setlist-picker-search-input"
          type="text"
          value={search}
          placeholder="find a bit by title or premise"
          autoComplete="off"
          disabled={full}
          onChange={(event) => setSearch(event.target.value)}
          // text-base below `sm` so iOS does not zoom on focus (see TextField).
          className="w-full rounded-md border border-ink-700 bg-ink-950 px-3 py-2 text-base text-fog-100 placeholder:text-fog-400/50 focus:border-tungsten-500 focus:outline-none disabled:opacity-50 sm:text-sm"
        />

        {full && (
          <p className="mt-2 font-mono text-[11px] text-alarm-400">
            A setlist holds 200 bits. This one is full.
          </p>
        )}

        {bits.isError && (
          <div className="mt-3">
            <ErrorNote
              error={bits.error}
              screen="setlist-picker"
              testId="setlist-picker-error"
              onRetry={() => void bits.refetch()}
            />
          </div>
        )}

        {bits.isPending && (
          <div className="mt-3 h-20 rounded bg-ink-800/60 animate-pulse motion-reduce:animate-none" />
        )}

        {bits.isSuccess && matches.length === 0 && (
          <p className="mt-3 font-mono text-[11px] text-fog-400">
            {available.length === 0
              ? "Every bit in the library is already on this set."
              : "Nothing matches that."}
          </p>
        )}

        {matches.length > 0 && (
          <ul className="mt-3 max-h-72 divide-y divide-ink-800 overflow-y-auto rounded border border-ink-800">
            {matches.map((bit) => (
              <li key={bit.id}>
                <button
                  data-testid={`setlist-picker-add-button-${bit.id}`}
                  type="button"
                  disabled={full}
                  onClick={() => {
                    onAdd(bit);
                    setSearch("");
                  }}
                  className="flex w-full items-baseline gap-3 px-3 py-2 text-left transition-colors hover:bg-ink-800 disabled:opacity-50"
                >
                  <span className="min-w-0 flex-1 truncate text-sm text-fog-100">
                    {bit.title}
                  </span>
                  <Duration seconds={bit.estimatedDurationSec} />
                </button>
              </li>
            ))}
          </ul>
        )}

        {/* A picker that silently stops at the cap would send someone hunting
            for a bit that is there. */}
        {bits.data !== undefined && bits.data.nextPageToken !== "" && (
          <p className="mt-2 font-mono text-[11px] text-fog-400">
            Showing the first 200 bits. Type to narrow.
          </p>
        )}
      </div>
    </section>
  );
}
