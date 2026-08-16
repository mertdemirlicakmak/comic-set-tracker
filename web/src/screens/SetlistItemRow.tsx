import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import type { CSSProperties, ReactNode, Ref } from "react";
import { Link } from "react-router";
import { Duration } from "../components/Duration";
import { StatusChip } from "../components/StatusChip";
import type { Bit } from "../gen/setlist/v1/bit_pb";
import { LIMITS } from "../lib/validate";

// One slot in the set. The dnd id is the BIT id, not the setlist_item id: a
// bit appears at most once per setlist (spec §4.1), so it is already unique
// within this list — and unlike the item id it exists for a slot the user
// just dragged in and has not saved yet.
export interface DraftItem {
  bitId: string;
  note: string;
  bit: Bit;
}

interface RowProps {
  item: DraftItem;
  position: number;
  onNoteChange: (note: string) => void;
  // Blur, not every keystroke: the note is the one field here written a
  // character at a time, and each commit is a round trip.
  onNoteCommit: () => void;
  onRemove: () => void;
}

export function SetlistItemRow(props: RowProps) {
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: props.item.bitId });

  return (
    <Row
      {...props}
      nodeRef={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      dragging={isDragging}
      handle={
        <button
          ref={setActivatorNodeRef}
          data-testid={`setlist-item-drag-handle-${String(props.position)}`}
          type="button"
          aria-label={`Reorder ${props.item.bit.title}`}
          {...attributes}
          {...listeners}
          className="cursor-grab touch-none self-center rounded py-1 text-center font-mono text-sm text-fog-400 transition-colors hover:text-tungsten-300 active:cursor-grabbing"
        >
          ⠿
        </button>
      }
    />
  );
}

// The same row with no dnd wiring at all, for when a conflict has frozen the
// builder.
//
// This is not merely a disabled state. A drag that is still held survives the
// panel appearing above the list, and dnd-kit goes on placing rows from the
// rects it measured when that drag started — so the row lands on top of the
// very panel explaining why it will not save. Unmounting the sortable makes
// that unrepresentable rather than just unlikely.
export function StaticSetlistItemRow(props: RowProps) {
  return (
    <Row
      {...props}
      dragging={false}
      handle={
        <button
          data-testid={`setlist-item-frozen-handle-${String(props.position)}`}
          type="button"
          disabled
          aria-label={`${props.item.bit.title} cannot be reordered until the setlist is reloaded`}
          className="self-center rounded py-1 text-center font-mono text-sm text-fog-400 opacity-40"
        >
          ⠿
        </button>
      }
    />
  );
}

function Row({
  item,
  position,
  onNoteChange,
  onNoteCommit,
  onRemove,
  nodeRef,
  style,
  dragging,
  handle,
}: RowProps & {
  nodeRef?: Ref<HTMLLIElement>;
  style?: CSSProperties;
  dragging: boolean;
  handle: ReactNode;
}) {
  const archived = item.bit.archivedAt !== undefined;
  const premise = item.bit.premise ?? "";

  return (
    <li
      ref={nodeRef}
      style={style}
      className={`grid grid-cols-[1.5rem_1.75rem_1fr_auto] items-start gap-x-2 gap-y-1 border-b border-ink-800 bg-ink-950 py-2.5 pr-2 sm:gap-x-3 ${
        dragging ? "relative z-10 opacity-90 shadow-lg shadow-ink-950" : ""
      }`}
    >
      {/* A separate activator, not the whole row: the row holds a text input
          and a link, and making all of it draggable would make both
          unusable. */}
      {handle}

      <span className="self-center pt-px text-right font-mono text-[11px] tabular-nums text-fog-400">
        {position}
      </span>

      <div className="min-w-0">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <Link
            data-testid={`setlist-item-bit-link-${item.bitId}`}
            to={`/bits/${item.bitId}`}
            className="truncate text-sm text-fog-100 transition-colors hover:text-tungsten-300"
          >
            {item.bit.title}
          </Link>
          {/* Spec §4.1: an archived bit stays on the setlist and still counts
              toward the duration. The builder flags it rather than dropping
              it, which would silently shorten a saved set. */}
          {archived && <StatusChip status={item.bit.status} archived />}
        </div>

        {premise !== "" && (
          <p className="mt-0.5 truncate text-xs text-fog-400">{premise}</p>
        )}

        <input
          data-testid={`setlist-item-note-input-${item.bitId}`}
          type="text"
          value={item.note}
          maxLength={LIMITS.setlistItemNoteMax}
          placeholder="note for this slot"
          autoComplete="off"
          onChange={(event) => onNoteChange(event.target.value)}
          onBlur={onNoteCommit}
          onKeyDown={(event) => {
            // Enter saves without waiting for a blur, and must not reach any
            // enclosing form.
            if (event.key === "Enter") {
              event.preventDefault();
              event.currentTarget.blur();
            }
          }}
          // text-base below `sm` so iOS does not zoom on focus (see
          // TextField). The builder is a 1280px surface (§7.3), so the 11px
          // this reverts to is what it is actually read at.
          className="mt-1.5 w-full max-w-md rounded border border-transparent bg-transparent px-1.5 py-0.5 font-mono text-base text-fog-200 placeholder:text-fog-400/40 hover:border-ink-700 focus:border-tungsten-500 focus:bg-ink-900 focus:outline-none sm:text-[11px]"
        />
      </div>

      <div className="flex items-center gap-2 self-center">
        <Duration seconds={item.bit.estimatedDurationSec} />
        <button
          data-testid={`setlist-item-remove-button-${item.bitId}`}
          type="button"
          aria-label={`Remove ${item.bit.title}`}
          onClick={onRemove}
          className="rounded px-1.5 py-0.5 font-mono text-[11px] text-fog-400 transition-colors hover:text-alarm-400"
        >
          ×
        </button>
      </div>
    </li>
  );
}
