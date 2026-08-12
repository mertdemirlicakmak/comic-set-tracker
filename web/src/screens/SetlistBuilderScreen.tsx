import { Code } from "@connectrpc/connect";
import {
  DndContext,
  KeyboardSensor,
  MeasuringStrategy,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import type { DragEndEvent } from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { useCallback, useRef, useState } from "react";
import { Link, useParams } from "react-router";
import { DurationMeter } from "../components/DurationMeter";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import type { Bit } from "../gen/setlist/v1/bit_pb";
import type { Setlist } from "../gen/setlist/v1/setlist_pb";
import { errorMessage, hasCode } from "../lib/errors";
import { useReorderSetlist, useSetlist } from "../lib/queries";
import { LIMITS } from "../lib/validate";
import { SetlistBitPicker } from "./SetlistBitPicker";
import type { DraftItem } from "./SetlistItemRow";
import { SetlistItemRow, StaticSetlistItemRow } from "./SetlistItemRow";
import { SetlistSettings } from "./SetlistSettings";

// The builder. Drag to reorder, pick to add, × to remove — and every one of
// those is the SAME call, a complete ordered replace (spec §6.4).
//
// The form is a separate component mounted only once the setlist has loaded,
// and keyed so a reload after a conflict remounts it: useState initialisers
// run once, so a draft seeded above this guard would capture undefined.
export function SetlistBuilderScreen() {
  const { setlistId = "" } = useParams();
  const setlist = useSetlist(setlistId);
  const [reloads, setReloads] = useState(0);

  if (setlist.isPending) {
    return <BuilderSkeleton />;
  }

  if (setlist.isError) {
    if (hasCode(setlist.error, Code.NotFound)) {
      return <MissingSetlist />;
    }
    return (
      <ErrorNote
        error={setlist.error}
        screen="setlist"
        testId="setlist-error-panel"
        onRetry={() => void setlist.refetch()}
      />
    );
  }

  if (setlist.data.setlist === undefined) {
    return <MissingSetlist />;
  }

  return (
    <Builder
      key={`${setlist.data.setlist.id}:${String(reloads)}`}
      setlist={setlist.data.setlist}
      // The bump has to WAIT for the refetch. Remounting first would re-seed
      // the draft from the same stale cache entry that caused the conflict,
      // and the screen would clear its own error while still showing the
      // order the server rejected.
      onReload={() => {
        void setlist.refetch().then(() => {
          setReloads((n) => n + 1);
        });
      }}
    />
  );
}

type SaveState = "clean" | "saving" | "conflict" | "failed";

function Builder({
  setlist,
  onReload,
}: {
  setlist: Setlist;
  onReload: () => void;
}) {
  const reorder = useReorderSetlist(setlist.id);

  // Two representations, on purpose. `draft` is what the user is dragging and
  // is authoritative for order; `confirmed` is the last thing the server
  // said, and is authoritative for the version and for every SUM on screen —
  // spec §4.3 puts the arithmetic on the server, so the meter lags a save
  // rather than computing a number the server never blessed.
  const [draft, setDraft] = useState<DraftItem[]>(() => toDraft(setlist));
  const [confirmed, setConfirmed] = useState<Setlist>(setlist);
  const [saveState, setSaveState] = useState<SaveState>("clean");
  const [saveError, setSaveError] = useState<unknown>(null);

  // The version the NEXT call must send. A ref, not state: the save loop below
  // reads it after an await, where a state variable would still be the value
  // captured when the closure was created.
  const version = useRef(setlist.version);
  // The newest draft that has not been sent, and whether a send is in flight.
  // Together they coalesce a burst of drags into one call per round trip
  // instead of a queue of stale ones.
  const queued = useRef<DraftItem[] | null>(null);
  const sending = useRef(false);

  const flush = useCallback(async () => {
    if (sending.current) {
      return;
    }
    sending.current = true;
    try {
      while (queued.current !== null) {
        const next = queued.current;
        queued.current = null;
        const response = await reorder.mutateAsync({
          items: next.map((item) => ({
            bitId: item.bitId,
            // An empty note is an absent note (spec §6.6), and the list is a
            // full replace, so sending it as absent is what clears it.
            note: item.note.trim() === "" ? undefined : item.note,
          })),
          expectedVersion: version.current,
        });
        if (response.setlist !== undefined) {
          version.current = response.setlist.version;
          setConfirmed(response.setlist);
        }
      }
      setSaveState("clean");
      setSaveError(null);
    } catch (err) {
      // Everything still queued is abandoned: it was computed against a
      // version the server has rejected, and re-sending it would either fail
      // again or clobber whatever did land.
      queued.current = null;
      setSaveError(err);
      setSaveState(hasCode(err, Code.FailedPrecondition) ? "conflict" : "failed");
    } finally {
      sending.current = false;
    }
  }, [reorder]);

  // Mirrors `draft` so a handler firing after a render — a note input's blur —
  // sends the newest list rather than the one its closure captured.
  const latest = useRef(draft);
  const put = useCallback((next: DraftItem[]) => {
    latest.current = next;
    setDraft(next);
  }, []);

  // The single write path. Every structural change goes through it, which is
  // why there is no Save button: the collection on screen IS the request body.
  const commit = useCallback(
    (next: DraftItem[]) => {
      put(next);
      queued.current = next;
      setSaveState("saving");
      void flush();
    },
    [flush, put],
  );

  // Typing a note edits locally and saves on blur. Committing per keystroke
  // would be correct — flush() coalesces — but it still costs one round trip
  // per pause in typing, and a note is the one field here that is written a
  // character at a time.
  const commitLatest = useCallback(() => {
    commit(latest.current);
  }, [commit]);

  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  function handleDragEnd(event: DragEndEvent) {
    const { active, over } = event;
    if (over === null || active.id === over.id) {
      return;
    }
    const from = draft.findIndex((item) => item.bitId === active.id);
    const to = draft.findIndex((item) => item.bitId === over.id);
    if (from === -1 || to === -1) {
      return;
    }
    commit(arrayMove(draft, from, to));
  }

  function addBit(bit: Bit) {
    if (draft.length >= LIMITS.setlistItemsMax) {
      return;
    }
    commit([...draft, { bitId: bit.id, note: "", bit }]);
  }

  const onSet = new Set(draft.map((item) => item.bitId));
  const frozen = saveState === "conflict";

  return (
    <div className="space-y-5">
      <Link
        data-testid="setlist-back-link"
        to="/setlists"
        className="inline-block font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
      >
        ← Setlists
      </Link>

      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
        <div className="min-w-0">
          <h1 className="text-xl leading-tight font-semibold text-fog-100">
            {confirmed.name}
          </h1>
          <p className="mt-1.5 font-mono text-[11px] text-fog-400">
            {draft.length === 0
              ? "empty"
              : `${String(draft.length)} bit${draft.length === 1 ? "" : "s"}`}
            {confirmed.isTemplate && " · template"}
            {` · v${String(confirmed.version)}`}
            <span
              data-testid="setlist-save-state"
              className={
                saveState === "saving"
                  ? " text-tungsten-300"
                  : saveState === "clean"
                    ? " text-fog-400"
                    : " text-alarm-400"
              }
            >
              {" · "}
              {saveLabel(saveState)}
            </span>
          </p>
        </div>

        <DurationMeter
          testId="setlist-duration-meter"
          totalSec={confirmed.estimatedDurationSec}
          targetSec={confirmed.targetDurationSec}
        />
      </div>

      <SetlistSettings
        setlist={confirmed}
        onUpdated={(updated) => {
          // A rename bumps the version too, so the builder has to adopt it or
          // the next drag would send a stale expected_version.
          version.current = updated.version;
          setConfirmed(updated);
        }}
      />

      {saveState === "conflict" && (
        <div
          data-testid="setlist-conflict-panel"
          className="rounded-md border border-alarm-400/40 bg-alarm-400/[0.07] px-3 py-2.5"
        >
          <p className="max-w-[70ch] text-xs leading-relaxed text-fog-200">
            This setlist changed somewhere else while you were building. Your
            last move was not saved, and nothing on screen is being sent until
            you reload — that is what stops it overwriting the other change.
          </p>
          <button
            data-testid="setlist-conflict-reload-button"
            type="button"
            onClick={onReload}
            className="mt-2.5 rounded bg-alarm-400 px-2.5 py-1 font-mono text-[11px] font-semibold uppercase tracking-wider text-ink-950 transition-opacity hover:opacity-90"
          >
            Reload the setlist
          </button>
        </div>
      )}

      {saveState === "failed" && (
        <div
          data-testid="setlist-save-error-panel"
          className="rounded-md border border-alarm-400/40 bg-alarm-400/[0.07] px-3 py-2.5"
        >
          <p className="font-mono text-xs break-words text-fog-200">
            {errorMessage(saveError)}
          </p>
          <button
            data-testid="setlist-save-retry-button"
            type="button"
            onClick={commitLatest}
            className="mt-2.5 rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-200 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
          >
            Try again
          </button>
        </div>
      )}

      {draft.length === 0 ? (
        <EmptyState
          headline="Nothing in this set yet."
          direction="Add bits below. Drag them into the order you want to walk on with — the running time updates as you go."
        />
      ) : frozen ? (
        // No DndContext at all while frozen — see StaticSetlistItemRow.
        <ul className="-mx-2 border-t border-ink-800 opacity-50">
          {draft.map((item, index) => (
            <StaticSetlistItemRow
              key={item.bitId}
              item={item}
              position={index + 1}
              onNoteChange={() => undefined}
              onNoteCommit={() => undefined}
              onRemove={() => undefined}
            />
          ))}
        </ul>
      ) : (
        <DndContext
          sensors={sensors}
          collisionDetection={closestCenter}
          onDragEnd={handleDragEnd}
          // Re-measure rather than trust rects cached at drag start: the
          // settings form opening moves this whole list down while it is
          // mounted, which is the case this option exists for. It is NOT what
          // saves the conflict panel — a held drag ignores it, which is why
          // that path unmounts the sortable entirely.
          measuring={{ droppable: { strategy: MeasuringStrategy.Always } }}
        >
          <SortableContext
            items={draft.map((item) => item.bitId)}
            strategy={verticalListSortingStrategy}
          >
            <ul className="-mx-2 border-t border-ink-800">
              {draft.map((item, index) => (
                <SetlistItemRow
                  key={item.bitId}
                  item={item}
                  position={index + 1}
                  onNoteChange={(note) => {
                    put(
                      latest.current.map((row) =>
                        row.bitId === item.bitId ? { ...row, note } : row,
                      ),
                    );
                  }}
                  onNoteCommit={commitLatest}
                  onRemove={() => {
                    commit(draft.filter((row) => row.bitId !== item.bitId));
                  }}
                />
              ))}
            </ul>
          </SortableContext>
        </DndContext>
      )}

      {!frozen && (
        <SetlistBitPicker
          excluded={onSet}
          full={draft.length >= LIMITS.setlistItemsMax}
          onAdd={addBit}
        />
      )}
    </div>
  );
}

function saveLabel(state: SaveState): string {
  switch (state) {
    case "saving":
      return "saving…";
    case "conflict":
      return "not saved";
    case "failed":
      return "save failed";
    default:
      return "saved";
  }
}

// The server orders items by position and populates each one's bit, so this is
// a straight map. The guard is not defensive noise: SetlistItem.bit is a
// message field, so it is optional on the wire even though the server always
// sets it, and dropping a slot is better than rendering a blank row.
function toDraft(setlist: Setlist): DraftItem[] {
  return setlist.items.flatMap((item) =>
    item.bit === undefined
      ? []
      : [{ bitId: item.bitId, note: item.note ?? "", bit: item.bit }],
  );
}

function MissingSetlist() {
  return (
    <EmptyState
      headline="No setlist with that id."
      direction="It was deleted, or the address is a typo. The setlists screen has everything that exists."
      action={
        <Link
          data-testid="setlist-missing-link"
          to="/setlists"
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
        >
          Open setlists
        </Link>
      }
    />
  );
}

function BuilderSkeleton() {
  return (
    <div className="space-y-4">
      <div className="h-3 w-20 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
      <div className="h-6 w-1/3 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
      <div className="h-10 w-40 rounded bg-ink-900 animate-pulse motion-reduce:animate-none" />
      <div className="h-48 rounded bg-ink-900 animate-pulse motion-reduce:animate-none" />
    </div>
  );
}
