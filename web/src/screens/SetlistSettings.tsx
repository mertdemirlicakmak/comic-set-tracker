import type { FormEvent } from "react";
import { useState } from "react";
import { useNavigate } from "react-router";
import { DurationField } from "../components/DurationField";
import { ErrorNote } from "../components/ErrorNote";
import { TextField } from "../components/TextField";
import type { Setlist } from "../gen/setlist/v1/setlist_pb";
import { fieldErrors } from "../lib/errors";
import { formatDuration, parseDuration } from "../lib/format";
import {
  useDeleteSetlist,
  useDuplicateSetlist,
  useUpdateSetlist,
} from "../lib/queries";
import { LIMITS, overLimit } from "../lib/validate";
import { SetlistExport } from "./SetlistExport";

// Name, slot and template flag — everything about a setlist that is not its
// items (spec §6.2). It lives inside the builder rather than on a screen of
// its own because every one of these bumps the version, and being sent
// elsewhere to rename a set would come back to a builder holding a stale one.
//
// onUpdated hands the new Setlist back so the builder can adopt that version.
export function SetlistSettings({
  setlist,
  onUpdated,
}: {
  setlist: Setlist;
  onUpdated: (setlist: Setlist) => void;
}) {
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [confirmingDelete, setConfirmingDelete] = useState(false);

  const update = useUpdateSetlist(setlist.id);
  const duplicate = useDuplicateSetlist();
  const remove = useDeleteSetlist();

  const [name, setName] = useState(setlist.name);
  const [target, setTarget] = useState(
    setlist.targetDurationSec === 0
      ? ""
      : formatDuration(setlist.targetDurationSec),
  );
  const [isTemplate, setIsTemplate] = useState(setlist.isTemplate);
  const [local, setLocal] = useState(new Map<string, string>());

  const serverErrors = fieldErrors(update.error);
  const errors = new Map([...serverErrors, ...local]);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    update.reset();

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

    update.mutate(
      { name: name.trim(), targetDurationSec: seconds, isTemplate },
      {
        onSuccess: (response) => {
          if (response.setlist !== undefined) {
            onUpdated(response.setlist);
            setOpen(false);
          }
        },
      },
    );
  }

  return (
    <section className="rounded-md border border-ink-700 bg-ink-900">
      <header className="flex flex-wrap items-center gap-2 px-3 py-2">
        <button
          data-testid="setlist-settings-toggle"
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
        >
          {open ? "Hide settings" : "Settings"}
        </button>

        <button
          data-testid="setlist-duplicate-button"
          type="button"
          disabled={duplicate.isPending}
          onClick={() => {
            duplicate.mutate(setlist.id, {
              onSuccess: (response) => {
                if (response.setlist !== undefined) {
                  navigate(`/setlists/${response.setlist.id}`);
                }
              },
            });
          }}
          className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300 disabled:opacity-50"
        >
          {duplicate.isPending ? "Copying…" : "Duplicate"}
        </button>

        {/* Export lives in this bar rather than beside the duration meter
            because everything here acts on the setlist as a whole. It takes
            the id only: the PDF's name, its totals and its ordering are all
            the server's (spec §4.3), so there is nothing local to pass. */}
        <SetlistExport setlistId={setlist.id} />

        {!confirmingDelete && (
          <button
            data-testid="setlist-delete-button"
            type="button"
            onClick={() => setConfirmingDelete(true)}
            className="ml-auto rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-alarm-400/60 hover:text-alarm-400"
          >
            Delete
          </button>
        )}
      </header>

      {duplicate.isError && (
        <div className="px-3 pb-3">
          <ErrorNote
            error={duplicate.error}
            screen="setlist"
            testId="setlist-duplicate-error"
          />
        </div>
      )}

      {/* Inline, never window.confirm: a native dialog is invisible to the
          DOM, so nothing can test it. Unlike archiving a bit, this really is
          gone — there is no soft delete for a setlist. */}
      {confirmingDelete && (
        <div className="border-t border-ink-800 px-3 py-3">
          <p className="max-w-[70ch] text-xs leading-relaxed text-fog-200">
            Deleting this setlist removes it and its order for good — there is
            no archive to bring it back from. The bits themselves are
            untouched, and any show already built from it keeps its record.
          </p>
          <div className="mt-2.5 flex items-center gap-2">
            <button
              data-testid="setlist-delete-confirm-button"
              type="button"
              disabled={remove.isPending}
              onClick={() => {
                remove.mutate(setlist.id, {
                  onSuccess: () => void navigate("/setlists", { replace: true }),
                });
              }}
              className="rounded bg-alarm-400 px-2.5 py-1 font-mono text-[11px] font-semibold uppercase tracking-wider text-ink-950 transition-opacity hover:opacity-90 disabled:opacity-50"
            >
              {remove.isPending ? "Deleting…" : "Delete it"}
            </button>
            <button
              data-testid="setlist-delete-cancel-button"
              type="button"
              onClick={() => setConfirmingDelete(false)}
              className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
            >
              Keep it
            </button>
          </div>
          {remove.isError && (
            <div className="mt-2.5">
              <ErrorNote
                error={remove.error}
                screen="setlist"
                testId="setlist-delete-error"
              />
            </div>
          )}
        </div>
      )}

      {open && (
        <form
          data-testid="setlist-settings-form"
          onSubmit={handleSubmit}
          className="space-y-4 border-t border-ink-800 px-3 py-4"
        >
          <TextField
            label="Name"
            testId="setlist-settings-name-input"
            value={name}
            onChange={setName}
            max={LIMITS.setlistNameMax}
            error={errors.get("name")}
          />

          <DurationField
            label="Slot"
            hint="mm:ss — 1:30, 1.30 and 1,30 all work, up to 360:00"
            testId="setlist-settings-target-input"
            value={target}
            onChange={setTarget}
            maxSec={LIMITS.setlistTargetMaxSec}
            error={errors.get("target_duration_sec")}
          />

          <label className="inline-flex items-center gap-2 text-xs text-fog-200">
            <input
              data-testid="setlist-settings-template-toggle"
              type="checkbox"
              checked={isTemplate}
              onChange={(event) => setIsTemplate(event.target.checked)}
              className="size-3.5 accent-tungsten-400"
            />
            Keep as a template
          </label>

          {update.isError && serverErrors.size === 0 && (
            <ErrorNote
              error={update.error}
              screen="setlist"
              testId="setlist-settings-error"
            />
          )}

          <div className="flex items-center gap-3">
            <button
              data-testid="setlist-settings-save-button"
              type="submit"
              disabled={update.isPending}
              className="rounded-md bg-tungsten-400 px-3 py-1.5 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300 disabled:opacity-50"
            >
              {update.isPending ? "Saving…" : "Save settings"}
            </button>
            <button
              data-testid="setlist-settings-cancel-button"
              type="button"
              onClick={() => setOpen(false)}
              className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
            >
              Cancel
            </button>
          </div>
        </form>
      )}
    </section>
  );
}
