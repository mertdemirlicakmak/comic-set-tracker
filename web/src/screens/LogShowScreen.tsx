import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import { SelectField } from "../components/SelectField";
import type { Bit } from "../gen/setlist/v1/bit_pb";
import type { Outcome } from "../gen/setlist/v1/common_pb";
import type { Show } from "../gen/setlist/v1/show_pb";
import {
  formatCivilDate,
  newLogIdempotencyKey,
  todayCivilDate,
} from "../lib/format";
import { OUTCOMES, outcomeLabel } from "../lib/labels";
import type { PendingLog } from "../lib/logQueue";
import {
  discardLog,
  enqueueLog,
  useLogDrain,
  useLogQueue,
  useRetryLog,
} from "../lib/logQueue";
import {
  usePickerBits,
  useSetlist,
  useSetlistOptions,
  useShow,
  useShowsOnDate,
  useVenues,
} from "../lib/queries";
import { getLastLoggedSetlistId, setLastLoggedSetlistId } from "../lib/storage";
import { LIMITS, overLimit } from "../lib/validate";

// The 60-second screen (spec §7.2). One tap from the app root gets here with
// tonight's show and its setlist already on screen; every performed bit is
// one more tap; untapped rows are CUT — a derived fact, worn as a visible
// label so it reads as a decision, not an omission. Submit is optimistic:
// the log is written to the phone first (lib/logQueue) and the basement's
// network is somebody else's problem.
//
// ?show= overrides the tonight prefill, which is how a past show gets logged
// late from its edit screen.

interface Receipt {
  showId: string;
  performed: { title: string; outcome: Outcome }[];
  cut: string[];
}

export function LogShowScreen() {
  const [params, setParams] = useSearchParams();
  const showParam = params.get("show");
  const today = todayCivilDate();

  const tonight = useShowsOnDate(today);
  const explicit = useShow(showParam ?? "", showParam !== null);
  const venues = useVenues();
  const queue = useLogQueue();
  const [receipt, setReceipt] = useState<Receipt | null>(null);

  const todaysShows = tonight.data?.shows ?? [];
  // A chip tap turns into ?show= — but that show is already in hand from the
  // tonight list, and waiting on GetShow anyway would unmount the form (and
  // drop its taps) for the length of a fetch. The list row stands in until
  // GetShow lands; same id, same key, no flicker.
  const fromList =
    showParam === null
      ? todaysShows[0]
      : todaysShows.find((s) => s.id === showParam);
  const show = (showParam !== null ? explicit.data?.show : undefined) ?? fromList;

  const venueName = (id: string) =>
    (venues.data?.venues ?? []).find((venue) => venue.id === id)?.name ?? "…";

  if (receipt !== null) {
    return (
      <LogReceipt
        receipt={receipt}
        onDone={() => setReceipt(null)}
      />
    );
  }

  const failed = showParam !== null ? explicit : tonight;
  const loading =
    show === undefined &&
    (showParam !== null ? explicit.isPending : tonight.isPending);

  return (
    <div className="mx-auto max-w-xl space-y-4">
      {queue.length > 0 && <QueuePanel />}

      {loading && (
        <div className="space-y-3">
          <div className="h-5 w-48 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
          <div className="h-40 rounded bg-ink-800/60 animate-pulse motion-reduce:animate-none" />
        </div>
      )}

      {/* An error only matters if it left us with nothing to render — a
          GetShow hiccup behind a list-served stand-in does not block taps. */}
      {failed.isError && show === undefined && (
        <ErrorNote
          error={failed.error}
          screen="log"
          testId="log-error-panel"
          onRetry={() => void failed.refetch()}
        />
      )}

      {!loading && !failed.isError && show === undefined && (
        <EmptyState
          headline="No show on the books tonight."
          direction="The log wants the show created ahead of time — venue and room size are afternoon decisions, not stage ones. Put it on the books, then this screen is nothing but taps."
          action={
            <Link
              data-testid="log-empty-create-link"
              to="/shows/new"
              className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
            >
              Create tonight&rsquo;s show
            </Link>
          }
        />
      )}

      {show !== undefined && (
        <>
          <div className="flex items-baseline justify-between gap-3">
            <h1 className="text-lg font-semibold text-fog-100">
              {show.date === today ? "Tonight" : formatCivilDate(show.date)}
              <span className="text-fog-400"> · </span>
              {venueName(show.venueId)}
            </h1>
          </div>

          {todaysShows.length > 1 && show.date === today && (
            <div className="flex flex-wrap gap-1.5">
              {todaysShows.map((candidate) => (
                <button
                  key={candidate.id}
                  data-testid={`log-show-chip-${candidate.id}`}
                  type="button"
                  aria-pressed={candidate.id === show.id}
                  onClick={() => {
                    const next = new URLSearchParams(params);
                    next.set("show", candidate.id);
                    setParams(next, { replace: true });
                  }}
                  className={`rounded border px-2.5 py-1.5 font-mono text-[11px] uppercase tracking-wider transition-colors ${
                    candidate.id === show.id
                      ? "border-tungsten-500 bg-tungsten-500/10 text-tungsten-300"
                      : "border-ink-700 text-fog-400 hover:border-tungsten-500 hover:text-tungsten-300"
                  }`}
                >
                  {venueName(candidate.venueId)}
                </button>
              ))}
            </div>
          )}

          {show.logged ? (
            // Said before the taps, not after them. One log per show (spec
            // §6.5), so a set tapped out on a screen like this could only ever
            // earn a failed_precondition at submit — 40 taps for a refusal.
            <div className="rounded-md border border-ok-400/40 bg-ok-400/[0.07] px-3 py-2.5">
              <p className="font-mono text-[11px] font-semibold uppercase tracking-[0.18em] text-ok-400">
                Already logged
              </p>
              <p className="mt-1 text-xs leading-relaxed text-fog-200">
                This night is on the record. One log per show in v1 —
                correcting one arrives in v1.5.
              </p>
              <Link
                data-testid="log-logged-show-link"
                to={`/shows/${show.id}`}
                className="mt-2 inline-block font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
              >
                Read what was recorded
              </Link>
            </div>
          ) : queue.some((log) => log.showId === show.id) ? (
            <p className="rounded-md border border-ink-700 bg-ink-900 px-3 py-2.5 text-xs leading-relaxed text-fog-400">
              This show&rsquo;s log is already written and waiting above — one
              log per show (spec §6.5). Discard it there if it was a mistake.
            </p>
          ) : (
            <LogForm key={show.id} show={show} onLogged={setReceipt} />
          )}
        </>
      )}
    </div>
  );
}

// The tap surface. Mounted keyed by show id so switching shows drops every
// tap — outcomes belong to a night, not to a screen visit.
function LogForm({
  show,
  onLogged,
}: {
  show: Show;
  onLogged: (receipt: Receipt) => void;
}) {
  const drain = useLogDrain();
  const setlistOptions = useSetlistOptions();

  const [override, setOverride] = useState<string | null>(null);
  const [taps, setTaps] = useState(new Map<string, Outcome>());
  const [offList, setOffList] = useState<Bit[]>([]);
  const [adding, setAdding] = useState(false);
  const [notes, setNotes] = useState("");

  // Prefill (spec §7.2): the show's attached setlist, else the last one
  // logged — but only if it still exists; a deleted setlist prefills
  // nothing rather than a not_found.
  const options = setlistOptions.data?.setlists ?? [];
  const lastLogged = getLastLoggedSetlistId();
  const fallback =
    lastLogged !== null && options.some((s) => s.id === lastLogged)
      ? lastLogged
      : "";
  const setlistId = override ?? show.setlistId ?? fallback;

  const setlist = useSetlist(setlistId);
  const items = setlist.data?.setlist?.items ?? [];
  const onSetlist = new Set(items.map((item) => item.bitId));
  const offRows = offList.filter((bit) => !onSetlist.has(bit.id));

  function tap(bitId: string, outcome: Outcome) {
    setTaps((prev) => {
      const next = new Map(prev);
      if (prev.get(bitId) === outcome) {
        next.delete(bitId);
      } else {
        next.set(bitId, outcome);
      }
      return next;
    });
  }

  const performedItems = items.filter((item) => taps.has(item.bitId));
  const performedOff = offRows.filter((bit) => taps.has(bit.id));
  const cutItems = items.filter((item) => !taps.has(item.bitId));
  const notesTooLong = overLimit(notes, LIMITS.logNotesMax);

  function handleSubmit() {
    const entry = (bitId: string): { bitId: string; outcome: Outcome }[] => {
      const outcome = taps.get(bitId);
      return outcome === undefined ? [] : [{ bitId, outcome }];
    };
    const trimmedNotes = notes.trim();
    const log: PendingLog = {
      showId: show.id,
      setlistId,
      // Performed bits only, in setlist order, off-list after (spec §6.5).
      entries: [
        ...items.flatMap((item) => entry(item.bitId)),
        ...offRows.flatMap((bit) => entry(bit.id)),
      ],
      notes: trimmedNotes === "" ? undefined : trimmedNotes,
      idempotencyKey: newLogIdempotencyKey(),
      cutCount: cutItems.length,
    };

    setLastLoggedSetlistId(setlistId);
    enqueueLog(log);
    void drain();
    onLogged({
      showId: show.id,
      performed: [
        ...performedItems.map((item) => ({
          title: item.bit?.title ?? "…",
          outcome: taps.get(item.bitId) as Outcome,
        })),
        ...performedOff.map((bit) => ({
          title: bit.title,
          outcome: taps.get(bit.id) as Outcome,
        })),
      ],
      cut: cutItems.map((item) => item.bit?.title ?? "…"),
    });
    window.scrollTo({ top: 0 });
  }

  const sets = options.filter((s) => !s.isTemplate);
  const templates = options.filter((s) => s.isTemplate);

  return (
    <div className="space-y-4">
      <SelectField
        label="Setlist"
        testId="log-setlist-select"
        value={setlistId}
        onChange={(next) => setOverride(next)}
        hint={
          show.setlistId !== undefined && setlistId !== show.setlistId
            ? "Plans changed in the parking lot — the switch is saved back to the show."
            : undefined
        }
      >
        {setlistId === "" && (
          <option value="" disabled>
            Pick what you walked on with…
          </option>
        )}
        {sets.map((s) => (
          <option key={s.id} value={s.id}>
            {s.name}
          </option>
        ))}
        {templates.length > 0 && (
          <optgroup label="Templates">
            {templates.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </optgroup>
        )}
      </SelectField>

      {setlistId !== "" && setlist.isPending && (
        <div className="h-48 rounded bg-ink-800/60 animate-pulse motion-reduce:animate-none" />
      )}

      {setlist.isError && (
        <ErrorNote
          error={setlist.error}
          screen="log"
          testId="log-setlist-error-panel"
          onRetry={() => void setlist.refetch()}
        />
      )}

      {setlist.isSuccess && items.length === 0 && (
        <p className="rounded-md border border-dashed border-ink-700 px-3 py-4 text-center text-xs text-fog-400">
          This setlist is empty. Off-list taps below still count.
        </p>
      )}

      {(items.length > 0 || offRows.length > 0) && (
        <p className="font-mono text-[11px] text-fog-400">
          Tap what happened. Untapped rows are logged as{" "}
          <span className="text-fog-200">cut</span> — that is the record, not
          a gap in it.
        </p>
      )}

      {items.length > 0 && (
        <ul className="space-y-3">
          {items.map((item, index) => (
            <LogBitRow
              key={item.bitId}
              bitId={item.bitId}
              position={index + 1}
              title={item.bit?.title ?? "…"}
              tapped={taps.get(item.bitId)}
              offList={false}
              onTap={tap}
            />
          ))}
        </ul>
      )}

      {offRows.length > 0 && (
        <ul className="space-y-3 border-t border-ink-800 pt-3">
          {offRows.map((bit, index) => (
            <LogBitRow
              key={bit.id}
              bitId={bit.id}
              position={items.length + index + 1}
              title={bit.title}
              tapped={taps.get(bit.id)}
              offList
              onTap={tap}
              onRemove={() =>
                setOffList((prev) => prev.filter((b) => b.id !== bit.id))
              }
            />
          ))}
        </ul>
      )}

      {setlistId !== "" && setlist.isSuccess && (
        <OffListAdder
          open={adding}
          onToggle={() => setAdding((prev) => !prev)}
          excluded={
            new Set([...onSetlist, ...offRows.map((bit) => bit.id)])
          }
          onAdd={(bit) => setOffList((prev) => [...prev, bit])}
        />
      )}

      <div>
        <label
          htmlFor="log-notes-input"
          className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400"
        >
          Notes — never required
        </label>
        <textarea
          id="log-notes-input"
          data-testid="log-notes-input"
          value={notes}
          rows={2}
          onChange={(event) => setNotes(event.target.value)}
          // text-base below `sm` so iOS does not zoom on focus (see
          // TextField) — this one sits inside the 60-second flow.
          className={`mt-2 w-full rounded-md border bg-ink-900 px-3 py-2 text-base text-fog-100 focus:outline-none sm:text-sm ${
            notesTooLong
              ? "border-alarm-400/60 focus:border-alarm-400"
              : "border-ink-700 focus:border-tungsten-500"
          }`}
        />
        {notesTooLong && (
          <p className="mt-1.5 text-xs text-alarm-400">
            Notes stop at {String(LIMITS.logNotesMax)}.
          </p>
        )}
      </div>

      {/* Sticky, bottom, full-width: the thumb is already there. */}
      <div className="sticky bottom-0 -mx-4 border-t border-ink-800 bg-ink-950/95 px-4 py-3 backdrop-blur">
        <div className="mx-auto flex max-w-xl items-center gap-3">
          <p
            data-testid="log-summary-count"
            className="font-mono text-[11px] tabular-nums text-fog-400"
          >
            {performedItems.length + performedOff.length} performed
            <span className="text-fog-400/60"> · </span>
            {cutItems.length} cut
          </p>
          <button
            data-testid="log-submit-button"
            type="button"
            disabled={setlistId === "" || !setlist.isSuccess || notesTooLong}
            onClick={handleSubmit}
            className="ml-auto h-12 flex-1 rounded-md bg-tungsten-400 text-[15px] font-semibold text-ink-950 transition-colors hover:bg-tungsten-300 disabled:opacity-50 sm:max-w-48"
          >
            Log show
          </button>
        </div>
      </div>
    </div>
  );
}

// One bit, four buttons, ≥44px targets (spec §7.2). The chip on an untapped
// row is the derived truth said out loud: on-list rows will be recorded as
// cut; off-list rows will simply not be sent.
function LogBitRow({
  bitId,
  position,
  title,
  tapped,
  offList,
  onTap,
  onRemove,
}: {
  bitId: string;
  position: number;
  title: string;
  tapped: Outcome | undefined;
  offList: boolean;
  onTap: (bitId: string, outcome: Outcome) => void;
  onRemove?: () => void;
}) {
  return (
    <li>
      <div className="flex items-baseline gap-2">
        <span className="w-5 shrink-0 text-right font-mono text-[11px] tabular-nums text-fog-400">
          {position}
        </span>
        <span className="min-w-0 flex-1 truncate text-sm font-medium text-fog-100">
          {title}
        </span>
        {tapped === undefined && (
          <span
            className={`inline-flex items-center rounded border px-1.5 py-0.5 font-mono text-[10px] uppercase tracking-[0.18em] ${
              offList
                ? "border-ink-700 text-fog-400/70"
                : "border-fog-400/40 text-fog-400"
            }`}
          >
            {offList ? "untapped — dropped" : "cut"}
          </span>
        )}
        {onRemove !== undefined && (
          <button
            data-testid={`log-offlist-remove-button-${bitId}`}
            type="button"
            onClick={onRemove}
            aria-label={`Remove ${title}`}
            className="font-mono text-[11px] uppercase text-fog-400 transition-colors hover:text-alarm-400"
          >
            ✕
          </button>
        )}
      </div>
      <div className="mt-1.5 ml-7 grid grid-cols-4 gap-1.5">
        {OUTCOMES.map((outcome) => (
          <button
            key={outcome.key}
            data-testid={`log-outcome-button-${outcome.key}-${bitId}`}
            type="button"
            aria-pressed={tapped === outcome.value}
            onClick={() => onTap(bitId, outcome.value)}
            className={`h-11 rounded-md border font-mono text-[11px] uppercase tracking-wider transition-colors ${
              tapped === outcome.value
                ? outcome.selected
                : "border-ink-700 text-fog-400 hover:border-fog-400/60"
            }`}
          >
            {outcome.label}
          </button>
        ))}
      </div>
    </li>
  );
}

// Material inserted on the fly (spec §6.5) — it happens, so the flow admits
// it, folded shut so the 60-second path never sees it.
function OffListAdder({
  open,
  onToggle,
  excluded,
  onAdd,
}: {
  open: boolean;
  onToggle: () => void;
  excluded: Set<string>;
  onAdd: (bit: Bit) => void;
}) {
  const [search, setSearch] = useState("");
  const bits = usePickerBits();

  const query = search.trim().toLowerCase();
  const available = (bits.data?.bits ?? []).filter(
    (bit) => !excluded.has(bit.id),
  );
  const matches = available.filter(
    (bit) => query === "" || bit.title.toLowerCase().includes(query),
  );

  if (!open) {
    return (
      <button
        data-testid="log-offlist-toggle-button"
        type="button"
        onClick={onToggle}
        className="w-full rounded-md border border-dashed border-ink-700 py-2 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
      >
        + did a bit that wasn&rsquo;t on the list
      </button>
    );
  }

  return (
    <section className="rounded-md border border-ink-700 bg-ink-900 p-3">
      <div className="flex items-center gap-3">
        <input
          data-testid="log-offlist-search-input"
          type="text"
          value={search}
          placeholder="find it by title"
          autoComplete="off"
          onChange={(event) => setSearch(event.target.value)}
          // text-base below `sm` so iOS does not zoom on focus (see TextField).
          className="w-full rounded-md border border-ink-700 bg-ink-950 px-3 py-2 text-base text-fog-100 placeholder:text-fog-400/50 focus:border-tungsten-500 focus:outline-none sm:text-sm"
        />
        <button
          data-testid="log-offlist-close-button"
          type="button"
          onClick={onToggle}
          className="shrink-0 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
        >
          Close
        </button>
      </div>

      {bits.isError && (
        <div className="mt-3">
          <ErrorNote
            error={bits.error}
            screen="log-offlist"
            testId="log-offlist-error-panel"
            onRetry={() => void bits.refetch()}
          />
        </div>
      )}

      {bits.isSuccess && matches.length === 0 && (
        <p className="mt-3 font-mono text-[11px] text-fog-400">
          {available.length === 0
            ? "Everything in the library is already on this log."
            : "Nothing matches that."}
        </p>
      )}

      {matches.length > 0 && (
        <ul className="mt-3 max-h-56 divide-y divide-ink-800 overflow-y-auto rounded border border-ink-800">
          {matches.map((bit) => (
            <li key={bit.id}>
              <button
                data-testid={`log-offlist-add-button-${bit.id}`}
                type="button"
                onClick={() => {
                  onAdd(bit);
                  setSearch("");
                }}
                className="w-full truncate px-3 py-2.5 text-left text-sm text-fog-100 transition-colors hover:bg-ink-800"
              >
                {bit.title}
              </button>
            </li>
          ))}
        </ul>
      )}

      {bits.data !== undefined && bits.data.nextPageToken !== "" && (
        <p className="mt-2 font-mono text-[11px] text-fog-400">
          Showing the first 200 bits. Type to narrow.
        </p>
      )}
    </section>
  );
}

// What was recorded, said back — from the taps themselves, before the server
// answers (optimistic, spec §7.2). Live status underneath comes from the
// queue: gone means saved, present means queued, rejection means a human
// decision is needed.
function LogReceipt({
  receipt,
  onDone,
}: {
  receipt: Receipt;
  onDone: () => void;
}) {
  const queue = useLogQueue();
  const drain = useLogDrain();
  const retry = useRetryLog();
  const entry = queue.find((log) => log.showId === receipt.showId);

  return (
    <div className="mx-auto max-w-xl space-y-4">
      {entry === undefined ? (
        <div className="rounded-md border border-ok-400/40 bg-ok-400/[0.07] px-3 py-2.5">
          <p className="font-mono text-[11px] font-semibold uppercase tracking-[0.18em] text-ok-400">
            Logged
          </p>
          <p className="mt-1 text-xs text-fog-200">
            On the record, versions snapshotted. Corrections are a v1.5
            surface — tonight is written.
          </p>
        </div>
      ) : entry.rejection === undefined ? (
        <div className="rounded-md border border-ink-700 bg-ink-900 px-3 py-2.5">
          <div className="flex items-start gap-3">
            <p className="font-mono text-[11px] font-semibold uppercase tracking-[0.18em] text-tungsten-300">
              Queued on this phone
            </p>
            <button
              data-testid="log-queue-send-button"
              type="button"
              onClick={() => void drain()}
              className="ml-auto rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
            >
              Send now
            </button>
          </div>
          <p className="mt-1 text-xs leading-relaxed text-fog-400">
            No network needed tonight — it retries itself and survives closing
            the app. Pocket the phone.
          </p>
        </div>
      ) : (
        <div className="rounded-md border border-alarm-400/40 bg-alarm-400/[0.07] px-3 py-2.5">
          <p className="font-mono text-[11px] font-semibold uppercase tracking-[0.18em] text-alarm-400">
            The server refused it
          </p>
          <p className="mt-1 font-mono text-xs break-words text-fog-200">
            {entry.rejection}
          </p>
          <div className="mt-2 flex items-center gap-2">
            <button
              data-testid="log-queue-retry-button"
              type="button"
              onClick={() => void retry(entry.showId)}
              className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
            >
              Try again
            </button>
            <button
              data-testid="log-queue-discard-button"
              type="button"
              onClick={() => {
                discardLog(entry.showId);
                onDone();
              }}
              className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-alarm-400 hover:text-alarm-400"
            >
              Discard and re-tap
            </button>
          </div>
        </div>
      )}

      <ul className="-mx-3 divide-y divide-ink-800 border-y border-ink-800">
        {receipt.performed.map((row, index) => (
          <li
            key={`${row.title}-${String(index)}`}
            className="flex items-baseline gap-3 px-3 py-2.5"
          >
            <span className="min-w-0 flex-1 truncate text-sm text-fog-100">
              {row.title}
            </span>
            <span className="font-mono text-[11px] uppercase tracking-wider text-fog-200">
              {outcomeLabel(row.outcome)}
            </span>
          </li>
        ))}
        {receipt.cut.map((title, index) => (
          <li
            key={`${title}-${String(index)}`}
            className="flex items-baseline gap-3 px-3 py-2.5"
          >
            <span className="min-w-0 flex-1 truncate text-sm text-fog-400">
              {title}
            </span>
            <span className="font-mono text-[11px] uppercase tracking-wider text-fog-400/70">
              cut
            </span>
          </li>
        ))}
      </ul>

      <Link
        data-testid="log-receipt-shows-link"
        to="/shows"
        className="inline-block font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
      >
        Back to shows
      </Link>
    </div>
  );
}

// Logs written on this phone that the server has not accepted yet — the
// reload-surface of the queue. Almost always empty or one row.
function QueuePanel() {
  const queue = useLogQueue();
  const drain = useLogDrain();
  const retry = useRetryLog();

  return (
    <div className="space-y-2">
      {queue.map((log) => (
        <div
          key={log.showId}
          className={`rounded-md border px-3 py-2.5 ${
            log.rejection === undefined
              ? "border-ink-700 bg-ink-900"
              : "border-alarm-400/40 bg-alarm-400/[0.07]"
          }`}
        >
          <div className="flex items-start gap-3">
            <p
              className={`font-mono text-[11px] font-semibold uppercase tracking-[0.18em] ${
                log.rejection === undefined
                  ? "text-tungsten-300"
                  : "text-alarm-400"
              }`}
            >
              {log.rejection === undefined
                ? "A log is queued on this phone"
                : "The server refused a queued log"}
            </p>
            <p className="ml-auto shrink-0 font-mono text-[11px] tabular-nums text-fog-400">
              {log.entries.length} performed · {log.cutCount} cut
            </p>
          </div>
          {log.rejection !== undefined && (
            <p className="mt-1 font-mono text-xs break-words text-fog-200">
              {log.rejection}
            </p>
          )}
          <div className="mt-2 flex items-center gap-2">
            {log.rejection === undefined ? (
              <button
                data-testid={`log-queued-send-button-${log.showId}`}
                type="button"
                onClick={() => void drain()}
                className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
              >
                Send now
              </button>
            ) : (
              <button
                data-testid={`log-queued-retry-button-${log.showId}`}
                type="button"
                onClick={() => void retry(log.showId)}
                className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
              >
                Try again
              </button>
            )}
            <button
              data-testid={`log-queued-discard-button-${log.showId}`}
              type="button"
              onClick={() => discardLog(log.showId)}
              className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-alarm-400 hover:text-alarm-400"
            >
              Discard
            </button>
          </div>
        </div>
      ))}
    </div>
  );
}
