import type { ReactNode } from "react";
import { BitStatus } from "../gen/setlist/v1/bit_pb";
import { useTags } from "../lib/queries";

// Three axes, three visible controls, no filter menu. Status is a statement
// about the material and archival is a statement about visibility (spec
// §4.1); a tag is neither. Folding them into one dropdown would hide two of
// them behind the third.
//
// "Include archived" is worded exactly as the wire behaves: include_archived
// widens the list to ALL bits, archived and not. It is not an archive view.

export const STATUS_OPTIONS = [
  { key: "all", status: BitStatus.UNSPECIFIED, label: "All" },
  { key: "draft", status: BitStatus.DRAFT, label: "Draft" },
  { key: "active", status: BitStatus.ACTIVE, label: "Active" },
  { key: "retired", status: BitStatus.RETIRED, label: "Retired" },
] as const;

// The URL is the filter's only home, so both directions of the mapping live
// next to the options they read: a filtered library survives a reload, a
// paste into a phone, and the browser's back button off a bit.
export function statusFromParam(value: string | null): BitStatus {
  const option = STATUS_OPTIONS.find((candidate) => candidate.key === value);
  return option === undefined ? BitStatus.UNSPECIFIED : option.status;
}

export function paramFromStatus(status: BitStatus): string {
  const option = STATUS_OPTIONS.find(
    (candidate) => candidate.status === status,
  );
  return option === undefined ? "all" : option.key;
}

interface LibraryFiltersProps {
  status: BitStatus;
  tagIds: string[];
  includeArchived: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onStatusChange: (status: BitStatus) => void;
  onToggleTag: (tagId: string) => void;
  onClearTags: () => void;
  onArchivedChange: (includeArchived: boolean) => void;
  onClearAll: () => void;
}

const control =
  "rounded border px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider transition-colors";
const off =
  "border-ink-700 text-fog-400 hover:border-tungsten-500 hover:text-tungsten-300";
const on = "border-tungsten-500 bg-tungsten-500/10 text-tungsten-300";

export function LibraryFilters({
  status,
  tagIds,
  includeArchived,
  open,
  onOpenChange,
  onStatusChange,
  onToggleTag,
  onClearTags,
  onArchivedChange,
  onClearAll,
}: LibraryFiltersProps) {
  // The vocabulary at query "" — the same cache entry TagPicker uses, so
  // opening the library after writing a bit costs no request.
  const tags = useTags("");
  const vocabulary = tags.data?.tags ?? [];
  const selected = new Set(tagIds);
  const active =
    (status === BitStatus.UNSPECIFIED ? 0 : 1) +
    tagIds.length +
    (includeArchived ? 1 : 0);

  return (
    <section className="rounded-md border border-ink-700 bg-ink-900">
      <header className="flex items-center gap-2 px-3 py-2">
        <button
          data-testid="library-filters-toggle"
          type="button"
          aria-expanded={open}
          onClick={() => onOpenChange(!open)}
          className={`${control} ${active > 0 ? on : off}`}
        >
          {open ? "Hide filters" : "Filters"}
          {active > 0 && ` · ${String(active)}`}
        </button>

        {active > 0 && (
          <button
            data-testid="library-clear-filters-button"
            type="button"
            onClick={onClearAll}
            className="font-mono text-[11px] text-fog-400 underline decoration-ink-700 underline-offset-4 transition-colors hover:text-tungsten-300"
          >
            Clear all
          </button>
        )}
      </header>

      {open && (
        <div className="border-t border-ink-800">
          <Row label="Status">
            <div className="flex flex-wrap gap-1.5">
              {STATUS_OPTIONS.map((option) => (
                <button
                  key={option.key}
                  data-testid={`library-status-filter-${option.key}`}
                  type="button"
                  aria-pressed={option.status === status}
                  onClick={() => onStatusChange(option.status)}
                  className={`${control} ${option.status === status ? on : off}`}
                >
                  {option.label}
                </button>
              ))}
            </div>
          </Row>

          <Row label="Tags">
            {tags.isError ? (
              <p className="font-mono text-[11px] text-alarm-400">
                Tags did not load. The list above is unfiltered.
              </p>
            ) : vocabulary.length === 0 ? (
              <p className="font-mono text-[11px] text-fog-400">
                No tags yet. Add one while writing a bit.
              </p>
            ) : (
              <div className="flex flex-wrap items-center gap-1.5">
                {vocabulary.map((tag) => (
                  <button
                    key={tag.id}
                    data-testid={`library-tag-filter-${tag.id}`}
                    type="button"
                    aria-pressed={selected.has(tag.id)}
                    onClick={() => onToggleTag(tag.id)}
                    className={`rounded border px-2 py-0.5 font-mono text-[11px] transition-colors ${
                      selected.has(tag.id)
                        ? "border-tungsten-500 bg-tungsten-500/10 text-tungsten-300"
                        : "border-ink-700 text-fog-200 hover:border-tungsten-500 hover:text-tungsten-300"
                    }`}
                  >
                    {tag.name}
                  </button>
                ))}

                {tagIds.length > 0 && (
                  <button
                    data-testid="library-tag-clear-button"
                    type="button"
                    onClick={onClearTags}
                    className="font-mono text-[11px] text-fog-400 underline decoration-ink-700 underline-offset-4 transition-colors hover:text-tungsten-300"
                  >
                    Clear tags
                  </button>
                )}
              </div>
            )}

            {/* A tag list that silently stops at the cap would send someone
                hunting for a tag that is there. */}
            {tags.data !== undefined && tags.data.nextPageToken !== "" && (
              <p className="mt-2 font-mono text-[11px] text-fog-400">
                Showing the first 200 tags.
              </p>
            )}

            {tagIds.length > 1 && (
              <p className="mt-2 font-mono text-[11px] text-fog-400">
                A bit has to carry every selected tag.
              </p>
            )}
          </Row>

          <Row label="Archived" last>
            <label className="inline-flex items-center gap-2 text-xs text-fog-200">
              <input
                data-testid="library-archived-toggle"
                type="checkbox"
                checked={includeArchived}
                onChange={(event) => onArchivedChange(event.target.checked)}
                className="size-3.5 accent-tungsten-400"
              />
              Include archived bits
            </label>
          </Row>
        </div>
      )}
    </section>
  );
}

// The label/content split the status panel already uses: mono eyebrow on the
// left at desktop width, stacked at 375px.
function Row({
  label,
  last = false,
  children,
}: {
  label: string;
  last?: boolean;
  children: ReactNode;
}) {
  return (
    <div
      className={`grid grid-cols-1 gap-x-6 gap-y-2 px-3 py-3 sm:grid-cols-[6rem_1fr] ${
        last ? "" : "border-b border-ink-800"
      }`}
    >
      <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400">
        {label}
      </p>
      <div className="min-w-0">{children}</div>
    </div>
  );
}
