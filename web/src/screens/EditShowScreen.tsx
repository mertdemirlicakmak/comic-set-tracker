import { Code } from "@connectrpc/connect";
import { Link, useNavigate, useParams } from "react-router";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import type { Show } from "../gen/setlist/v1/show_pb";
import { hasCode } from "../lib/errors";
import { formatCivilDate } from "../lib/format";
import { useShow, useUpdateShow } from "../lib/queries";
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

  return <EditShowForm show={show.data.show} />;
}

function EditShowForm({ show }: { show: Show }) {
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
            Afternoon decisions. The taps happen in the log.
          </p>
        </div>
        <Link
          data-testid="show-edit-log-link"
          to={`/log?show=${show.id}`}
          className="rounded-md border border-tungsten-500/60 px-3 py-1.5 text-sm font-semibold text-tungsten-300 transition-colors hover:bg-tungsten-400/10"
        >
          Log this show
        </Link>
      </div>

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
