import { Code } from "@connectrpc/connect";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import type { Bit } from "../gen/setlist/v1/bit_pb";
import { Outcome } from "../gen/setlist/v1/common_pb";
import type { Performance } from "../gen/setlist/v1/common_pb";
import type { Show } from "../gen/setlist/v1/show_pb";
import { hasCode } from "../lib/errors";
import { formatCivilDate } from "../lib/format";
import { outcomeLabel } from "../lib/labels";
import { useDeleteShow, useShow, useUpdateShow } from "../lib/queries";
import { ShowForm } from "./ShowForm";

// A show's details, correctable until (and after) it is logged. The form is
// mounted only once the show has loaded — a useState initialiser runs once,
// and prefills captured before data arrives are silently lost.
export function EditShowScreen() {
  const { showId = "" } = useParams();
  const show = useShow(showId);

  if (show.isPending) {
    return (
      <div className="max-w-2xl space-y-4">
        <div className="h-5 w-40 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
        <div className="h-64 rounded bg-ink-800/60 animate-pulse motion-reduce:animate-none" />
      </div>
    );
  }

  if (show.isError) {
    if (hasCode(show.error, Code.NotFound)) {
      return <MissingShow />;
    }
    return (
      <ErrorNote
        error={show.error}
        screen="show-edit"
        testId="show-edit-error-panel"
        onRetry={() => void show.refetch()}
      />
    );
  }

  if (show.data.show === undefined) {
    return <MissingShow />;
  }

  return (
    <EditShowForm
      show={show.data.show}
      performances={show.data.performances}
      bits={show.data.bits}
    />
  );
}

function EditShowForm({
  show,
  performances,
  bits,
}: {
  show: Show;
  performances: Performance[];
  bits: Bit[];
}) {
  const navigate = useNavigate();
  const updateShow = useUpdateShow(show.id);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold text-fog-100">
            {formatCivilDate(show.date)}
          </h1>
          <p className="mt-1 font-mono text-[11px] text-fog-400">
            {show.logged
              ? "Logged. The details below stay correctable; the log does not."
              : "Afternoon decisions. The taps happen in the log."}
          </p>
        </div>
        {/* One log per show (spec §6.5), so once it is written there is
            nothing to send anyone back to the log flow for. */}
        {!show.logged && (
          <Link
            data-testid="show-edit-log-link"
            to={`/log?show=${show.id}`}
            className="rounded-md border border-tungsten-500/60 px-3 py-1.5 text-sm font-semibold text-tungsten-300 transition-colors hover:bg-tungsten-400/10"
          >
            Log this show
          </Link>
        )}
      </div>

      {show.logged && <ShowLog performances={performances} bits={bits} />}

      <ShowForm
        screen="show-edit"
        initial={show}
        pending={updateShow.isPending}
        error={updateShow.error}
        submitLabel="Save show"
        onSubmit={(values) => {
          updateShow.mutate(
            {
              venueId: values.venueId,
              date: values.date,
              showType: values.showType,
              slotDurationSec: values.slotDurationSec,
              // Absent means "no change", and detaching is unsupported in
              // v1 — so an empty pick simply stays absent (show.proto).
              setlistId: values.setlistId === "" ? undefined : values.setlistId,
              // Always sent: UNSPECIFIED is how the bucket clears on update.
              audienceSizeBucket: values.audienceSizeBucket,
              // Always sent: present-but-empty clears the notes.
              notes: values.notes,
            },
            { onSuccess: () => navigate("/shows") },
          );
        }}
      />

      <DeleteShow show={show} onDeleted={() => void navigate("/shows")} />
    </div>
  );
}

// The log as recorded, read back from the server rather than from the taps
// that made it. This is what makes "it saved" checkable: the receipt in the
// log flow is optimistic and lives for one screen, while this survives a
// reload, a different phone, and a month.
function ShowLog({
  performances,
  bits,
}: {
  performances: Performance[];
  bits: Bit[];
}) {
  const titles = new Map(bits.map((bit) => [bit.id, bit.title]));
  const performed = performances.filter(
    (row) => row.outcome !== Outcome.CUT,
  ).length;

  return (
    <section className="rounded-md border border-ink-700 bg-ink-900">
      <header className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-ink-800 px-3 py-2.5">
        <p className="font-mono text-[11px] font-semibold uppercase tracking-[0.18em] text-ok-400">
          Logged
        </p>
        <p
          data-testid="show-edit-log-count"
          className="font-mono text-[11px] tabular-nums text-fog-400"
        >
          {performed} performed
          <span className="text-fog-400/60"> · </span>
          {performances.length - performed} cut
        </p>
        <p className="ml-auto font-mono text-[11px] text-fog-400">
          corrections are v1.5
        </p>
      </header>

      <ul className="divide-y divide-ink-800">
        {performances.map((row) => {
          const cut = row.outcome === Outcome.CUT;
          return (
            <li
              key={row.id}
              data-testid={`show-edit-log-row-${row.bitId}`}
              className="flex items-baseline gap-3 px-3 py-2"
            >
              <span className="w-5 shrink-0 text-right font-mono text-[11px] tabular-nums text-fog-400">
                {row.position}
              </span>
              <span
                className={`min-w-0 flex-1 truncate text-sm ${
                  cut ? "text-fog-400" : "text-fog-100"
                }`}
              >
                {/* A logged bit can be archived afterwards and still has to
                    render — which is why GetShow ships the bits and the
                    screen does not go looking in the library. */}
                {titles.get(row.bitId) ?? "a bit that no longer exists"}
              </span>
              <span
                className={`font-mono text-[11px] uppercase tracking-wider ${
                  cut ? "text-fog-400/70" : "text-fog-200"
                }`}
              >
                {outcomeLabel(row.outcome)}
              </span>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

// Deleting a show is for a plan that was wrong — a mistyped date, a booking
// that fell through. Once logged there is no delete to offer, only the reason:
// the server refuses it (show.proto), and a button that exists to fail is
// worse than no button.
function DeleteShow({
  show,
  onDeleted,
}: {
  show: Show;
  onDeleted: () => void;
}) {
  const deleteShow = useDeleteShow(show.id);
  const [confirming, setConfirming] = useState(false);

  if (show.logged) {
    return (
      <p className="border-t border-ink-800 pt-4 font-mono text-[11px] text-fog-400">
        A logged show cannot be deleted — the night is the record.
      </p>
    );
  }

  return (
    <div className="border-t border-ink-800 pt-4">
      {!confirming && (
        <button
          data-testid="show-edit-delete-button"
          type="button"
          onClick={() => setConfirming(true)}
          className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-alarm-400/60 hover:text-alarm-400"
        >
          Delete show
        </button>
      )}

      {/* Inline, never window.confirm — the same rule the bit archive
          follows: a native dialog is invisible to the DOM. */}
      {confirming && (
        <div className="rounded-md border border-alarm-400/40 bg-alarm-400/[0.07] px-3 py-2.5">
          <p className="max-w-[60ch] text-xs leading-relaxed text-fog-200">
            This takes the show off the books entirely. The setlist, the venue
            and every bit stay exactly as they are — a show is only the plan to
            be somewhere.
          </p>
          <div className="mt-2.5 flex items-center gap-2">
            <button
              data-testid="show-edit-delete-confirm-button"
              type="button"
              disabled={deleteShow.isPending}
              onClick={() => deleteShow.mutate(undefined, { onSuccess: onDeleted })}
              className="rounded bg-alarm-400 px-2.5 py-1 font-mono text-[11px] font-semibold uppercase tracking-wider text-ink-950 transition-opacity hover:opacity-90 disabled:opacity-50"
            >
              {deleteShow.isPending ? "Deleting…" : "Delete it"}
            </button>
            <button
              data-testid="show-edit-delete-cancel-button"
              type="button"
              onClick={() => setConfirming(false)}
              className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
            >
              Keep it
            </button>
          </div>

          {/* No retry button: pressing "Delete it" again IS the retry. A
              failed_precondition here means the show was logged from a phone
              while this screen was open, and the reload the error prompts is
              the correct next move. */}
          {deleteShow.isError && (
            <div className="mt-2.5">
              <ErrorNote
                error={deleteShow.error}
                screen="show-edit"
                testId="show-edit-delete-error"
              />
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function MissingShow() {
  return (
    <EmptyState
      headline="No such show."
      direction="It may never have existed — a stale link, a mistyped id. The books know nothing about it."
      action={
        <Link
          data-testid="show-edit-back-link"
          to="/shows"
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
        >
          Back to shows
        </Link>
      }
    />
  );
}
