import type { FormEvent } from "react";
import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { DurationField } from "../components/DurationField";
import { ErrorNote } from "../components/ErrorNote";
import { TextField } from "../components/TextField";
import { fieldErrors } from "../lib/errors";
import { parseDuration } from "../lib/format";
import { useCreateSetlist } from "../lib/queries";
import { LIMITS, overLimit } from "../lib/validate";

// A setlist starts as a name and a slot length. Bits arrive in the builder,
// because CreateSetlist takes none — membership only ever changes through
// ReorderSetlist (spec §6.4), and pretending otherwise here would mean two
// calls hidden behind one button.
export function CreateSetlistScreen() {
  const navigate = useNavigate();
  const createSetlist = useCreateSetlist();

  const [name, setName] = useState("");
  const [target, setTarget] = useState("");
  const [isTemplate, setIsTemplate] = useState(false);
  const [local, setLocal] = useState(new Map<string, string>());

  const serverErrors = fieldErrors(createSetlist.error);
  const errors = new Map([...serverErrors, ...local]);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    createSetlist.reset();

    const seconds = parseDuration(target, LIMITS.setlistTargetMaxSec);
    const problems = new Map<string, string>();
    if (name.trim() === "") {
      problems.set("name", "A setlist needs a name to be findable.");
    }
    if (overLimit(name, LIMITS.setlistNameMax)) {
      problems.set("name", `Names stop at ${String(LIMITS.setlistNameMax)}.`);
    }
    if (seconds === null) {
      problems.set(
        "target_duration_sec",
        "The slot reads as mm:ss, up to 360:00 — 1.30 and 1,30 work too. Leave it empty if it is not timed.",
      );
    }
    setLocal(problems);
    if (problems.size > 0 || seconds === null) {
      return;
    }

    createSetlist.mutate(
      { name: name.trim(), targetDurationSec: seconds, isTemplate },
      {
        onSuccess: (response) => {
          if (response.setlist !== undefined) {
            // replace: the empty-setlist form is not somewhere the back
            // button should return to from the builder.
            navigate(`/setlists/${response.setlist.id}`, { replace: true });
          }
        },
      },
    );
  }

  return (
    <form
      data-testid="setlist-new-form"
      onSubmit={handleSubmit}
      className="max-w-2xl space-y-5"
    >
      <div>
        <h1 className="text-lg font-semibold text-fog-100">New setlist</h1>
        <p className="mt-1 font-mono text-[11px] text-fog-400">
          Bits go in next, in the builder.
        </p>
      </div>

      <TextField
        label="Name"
        testId="setlist-new-name-input"
        value={name}
        onChange={setName}
        max={LIMITS.setlistNameMax}
        error={errors.get("name")}
      />

      <DurationField
        label="Slot"
        hint="mm:ss — 1:30, 1.30 and 1,30 all work, up to 360:00"
        testId="setlist-new-target-input"
        value={target}
        onChange={setTarget}
        maxSec={LIMITS.setlistTargetMaxSec}
        error={errors.get("target_duration_sec")}
      />

      <label className="inline-flex items-center gap-2 text-xs text-fog-200">
        <input
          data-testid="setlist-new-template-toggle"
          type="checkbox"
          checked={isTemplate}
          onChange={(event) => setIsTemplate(event.target.checked)}
          className="size-3.5 accent-tungsten-400"
        />
        Save as a template
      </label>
      <p className="font-mono text-[11px] text-fog-400">
        A template is grouped separately and kept out of the show log&rsquo;s
        prefill. Nothing else about it differs.
      </p>

      {createSetlist.isError && serverErrors.size === 0 && (
        <ErrorNote
          error={createSetlist.error}
          screen="setlist-new"
          testId="setlist-new-error-panel"
        />
      )}

      <div className="flex items-center gap-3 border-t border-ink-800 pt-4">
        <button
          data-testid="setlist-new-submit-button"
          type="submit"
          disabled={createSetlist.isPending}
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300 disabled:opacity-50"
        >
          {createSetlist.isPending ? "Creating…" : "Create setlist"}
        </button>
        <Link
          data-testid="setlist-new-cancel-link"
          to="/setlists"
          className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
        >
          Cancel
        </Link>
      </div>
    </form>
  );
}
