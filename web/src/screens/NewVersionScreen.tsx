import { Code } from "@connectrpc/connect";
import type { FormEvent } from "react";
import { useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import { TextField } from "../components/TextField";
import type { Bit, BitVersion } from "../gen/setlist/v1/bit_pb";
import {
  clearReviseDraft,
  loadReviseDraft,
  saveReviseDraft,
} from "../lib/drafts";
import { fieldErrors, hasCode } from "../lib/errors";
import { formatWhen, speechMeter } from "../lib/format";
import { useBit, useCreateBitVersion } from "../lib/queries";
import { LIMITS, overLimit } from "../lib/validate";

// A new version is the current body, edited. Prefilling it is the whole
// design: rewriting a bit means changing four words in the middle of it, and
// a blank box would make the version history a set of unrelated drafts.
//
// The form is a separate component mounted only once the bit has loaded — a
// useState initialiser runs on the first render, so an input mounted above
// the guard would capture undefined and lose the prefill silently.
export function NewVersionScreen() {
  const { bitId = "" } = useParams();
  const bit = useBit(bitId);

  if (bit.isPending) {
    return <FormSkeleton />;
  }

  if (bit.isError) {
    if (hasCode(bit.error, Code.NotFound)) {
      return <MissingBit />;
    }
    return (
      <ErrorNote
        error={bit.error}
        screen="bit-revise"
        testId="bit-revise-error-panel"
        onRetry={() => void bit.refetch()}
      />
    );
  }

  const { bit: loaded, currentVersion } = bit.data;
  if (loaded === undefined || currentVersion === undefined) {
    return <MissingBit />;
  }

  return <NewVersionForm bit={loaded} currentVersion={currentVersion} />;
}

function NewVersionForm({
  bit,
  currentVersion,
}: {
  bit: Bit;
  currentVersion: BitVersion;
}) {
  const navigate = useNavigate();
  const createVersion = useCreateBitVersion(bit.id);

  // Whatever the live save last wrote — but only a draft based on THIS
  // version. loadReviseDraft drops one whose base has moved on rather than
  // silently restoring an edit of an older body.
  const [initial] = useState(() =>
    loadReviseDraft(bit.id, currentVersion.versionNumber),
  );
  const [body, setBody] = useState(initial?.body ?? currentVersion.body);
  const [note, setNote] = useState(initial?.note ?? "");
  const [restored, setRestored] = useState(initial !== null);
  const [local, setLocal] = useState(new Map<string, string>());

  const serverErrors = fieldErrors(createVersion.error);
  const errors = new Map([...serverErrors, ...local]);
  const unchanged = body === currentVersion.body;

  // Live save, keyed by bit and base version. An edit backed out to exactly
  // the current body is no draft at all — the same judgement `unchanged`
  // makes about the submit button.
  useEffect(() => {
    if (unchanged && note === "") {
      clearReviseDraft(bit.id);
    } else {
      saveReviseDraft(bit.id, {
        fromVersion: currentVersion.versionNumber,
        body,
        note,
      });
    }
  }, [body, note, unchanged, bit.id, currentVersion.versionNumber]);

  function discardDraft() {
    setBody(currentVersion.body);
    setNote("");
    setLocal(new Map());
    createVersion.reset();
    clearReviseDraft(bit.id);
    setRestored(false);
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    createVersion.reset();

    const problems = new Map<string, string>();
    if (overLimit(body, LIMITS.bodyMax)) {
      problems.set("body", `The body stops at ${String(LIMITS.bodyMax)}.`);
    }
    if (overLimit(note, LIMITS.noteMax)) {
      problems.set("note", `The note stops at ${String(LIMITS.noteMax)}.`);
    }
    setLocal(problems);
    if (problems.size > 0) {
      return;
    }

    createVersion.mutate(
      { body, note: note.trim() },
      {
        onSuccess: () => {
          clearReviseDraft(bit.id);
          void navigate(`/bits/${bit.id}`);
        },
      },
    );
  }

  return (
    <form
      data-testid="bit-revise-form"
      onSubmit={handleSubmit}
      className="max-w-3xl space-y-5"
    >
      <div>
        <h1 className="text-lg font-semibold text-fog-100">New version</h1>
        <p className="mt-1 font-mono text-[11px] text-fog-400">
          {bit.title} · from v{currentVersion.versionNumber},{" "}
          {formatWhen(currentVersion.createdAt)}. Nothing is overwritten —
          v{currentVersion.versionNumber} stays where it is.
        </p>
        {restored && (
          <p className="mt-1 font-mono text-[11px] text-fog-400">
            Unsaved draft restored — the box shows your edit, not v
            {currentVersion.versionNumber}.{" "}
            <button
              data-testid="bit-revise-draft-discard-button"
              type="button"
              onClick={discardDraft}
              className="uppercase tracking-wider text-tungsten-300 transition-colors hover:text-tungsten-400"
            >
              Discard it
            </button>
          </p>
        )}
      </div>

      <TextField
        label="Body"
        testId="bit-revise-body-input"
        value={body}
        onChange={setBody}
        max={LIMITS.bodyMax}
        multiline
        rows={20}
        error={errors.get("body")}
        meter={speechMeter(body) ?? undefined}
      />

      <TextField
        label="What changed"
        testId="bit-revise-note-input"
        value={note}
        onChange={setNote}
        max={LIMITS.noteMax}
        error={errors.get("note")}
      />

      {createVersion.isError && serverErrors.size === 0 && (
        <ErrorNote
          error={createVersion.error}
          screen="bit-revise"
          testId="bit-revise-save-error"
        />
      )}

      <div className="flex flex-wrap items-center gap-3 border-t border-ink-800 pt-4">
        {/* Nothing deletes a version, so a version identical to the current
            one is noise in the history forever. Blocked rather than warned
            about. */}
        <button
          data-testid="bit-revise-submit-button"
          type="submit"
          disabled={createVersion.isPending || unchanged}
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300 disabled:opacity-50"
        >
          {createVersion.isPending
            ? "Saving…"
            : `Save as v${String(currentVersion.versionNumber + 1)}`}
        </button>
        <Link
          data-testid="bit-revise-cancel-link"
          to={`/bits/${bit.id}`}
          className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
        >
          Cancel
        </Link>
        {unchanged && (
          <p className="font-mono text-[11px] text-fog-400">
            Nothing has changed yet.
          </p>
        )}
      </div>
    </form>
  );
}

function MissingBit() {
  return (
    <EmptyState
      headline="No bit with that id."
      direction="Nothing here to revise. The library has everything that exists."
      action={
        <Link
          data-testid="bit-revise-missing-link"
          to="/bits"
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
        >
          Open the library
        </Link>
      }
    />
  );
}

function FormSkeleton() {
  return (
    <div className="max-w-3xl space-y-5">
      <div className="h-5 w-32 rounded bg-ink-800 animate-pulse motion-reduce:animate-none" />
      <div className="h-64 rounded bg-ink-900 animate-pulse motion-reduce:animate-none" />
      <div className="h-9 w-40 rounded bg-ink-900 animate-pulse motion-reduce:animate-none" />
    </div>
  );
}
