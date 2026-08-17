import { Code } from "@connectrpc/connect";
import type { FormEvent } from "react";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { DurationField } from "../components/DurationField";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import { FieldError } from "../components/FieldError";
import { TagPicker } from "../components/TagPicker";
import { TextField } from "../components/TextField";
import type { Bit } from "../gen/setlist/v1/bit_pb";
import { BitStatus } from "../gen/setlist/v1/bit_pb";
import {
  fieldErrorFor,
  fieldErrors,
  hasCode,
  withoutField,
} from "../lib/errors";
import { formatDuration, parseDuration } from "../lib/format";
import { useBit, useUpdateBit } from "../lib/queries";
import { LIMITS, overLimit, unaddedTag } from "../lib/validate";

// Metadata only: the body belongs to a version and is written on the revise
// screen. Splitting them is what keeps "I fixed a typo in the tag" out of the
// version history.
//
// The form is a separate component mounted only once the bit has loaded. A
// useState initialiser runs once, on the first render — put the inputs above
// this guard and every prefill captures undefined and is silently lost.
export function EditBitScreen() {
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
        screen="bit-edit"
        testId="bit-edit-error-panel"
        onRetry={() => void bit.refetch()}
      />
    );
  }

  if (bit.data.bit === undefined) {
    return <MissingBit />;
  }

  return <EditBitForm bit={bit.data.bit} />;
}

const STATUSES = [
  { key: "draft", status: BitStatus.DRAFT, label: "Draft" },
  { key: "active", status: BitStatus.ACTIVE, label: "Active" },
  { key: "retired", status: BitStatus.RETIRED, label: "Retired" },
] as const;

function EditBitForm({ bit }: { bit: Bit }) {
  const navigate = useNavigate();
  const updateBit = useUpdateBit(bit.id);

  const [title, setTitle] = useState(bit.title);
  const [premise, setPremise] = useState(bit.premise ?? "");
  const [duration, setDuration] = useState(
    bit.estimatedDurationSec === 0
      ? ""
      : formatDuration(bit.estimatedDurationSec),
  );
  const [status, setStatus] = useState(
    bit.status === BitStatus.UNSPECIFIED ? BitStatus.DRAFT : bit.status,
  );
  const [tagIds, setTagIds] = useState<string[]>(bit.tags.map((tag) => tag.id));
  // Owned here, not by TagPicker, so the submit can refuse to drop a tag
  // that was typed but never added — see TagPicker.
  const [tagSearch, setTagSearch] = useState("");
  const [local, setLocal] = useState(new Map<string, string>());

  const serverErrors = fieldErrors(updateBit.error);
  const errors = new Map([...serverErrors, ...local]);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    updateBit.reset();

    const seconds = parseDuration(duration);
    const problems = new Map<string, string>();
    if (title.trim() === "") {
      problems.set("title", "A bit needs a title to be findable.");
    }
    if (overLimit(title, LIMITS.titleMax)) {
      problems.set("title", `Titles stop at ${String(LIMITS.titleMax)}.`);
    }
    if (overLimit(premise, LIMITS.premiseMax)) {
      problems.set(
        "premise",
        `The premise stops at ${String(LIMITS.premiseMax)}.`,
      );
    }
    if (seconds === null) {
      problems.set(
        "estimated_duration_sec",
        "Runtime reads as mm:ss, up to 120:00 — 1.30 and 1,30 work too. Leave it empty if it is not timed.",
      );
    }
    if (tagSearch.trim() !== "") {
      problems.set("tag_ids", unaddedTag(tagSearch));
    }
    setLocal(problems);
    if (problems.size > 0 || seconds === null) {
      return;
    }

    // Every field is sent, present. That is what makes emptying the premise
    // box clear the premise (bit.proto: an empty string clears it) instead of
    // reading as "leave it alone", and tag_ids is a complete replace by
    // contract (CLAUDE.md).
    updateBit.mutate(
      {
        title: title.trim(),
        premise: premise.trim(),
        estimatedDurationSec: seconds,
        status,
        tagIds,
      },
      { onSuccess: () => void navigate(`/bits/${bit.id}`) },
    );
  }

  return (
    <form
      data-testid="bit-edit-form"
      onSubmit={handleSubmit}
      className="max-w-3xl space-y-5"
    >
      <div>
        <h1 className="text-lg font-semibold text-fog-100">Edit bit</h1>
        <p className="mt-1 font-mono text-[11px] text-fog-400">
          The body lives in the versions. Use New version to change what it
          says.
        </p>
      </div>

      <TextField
        label="Title"
        testId="bit-edit-title-input"
        value={title}
        onChange={setTitle}
        max={LIMITS.titleMax}
        error={errors.get("title")}
      />

      <TextField
        label="Premise"
        testId="bit-edit-premise-input"
        value={premise}
        onChange={setPremise}
        max={LIMITS.premiseMax}
        multiline
        rows={2}
        error={errors.get("premise")}
      />

      <DurationField
        testId="bit-edit-duration-input"
        value={duration}
        onChange={setDuration}
        error={errors.get("estimated_duration_sec")}
      />

      <div>
        <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400">
          Status
        </p>
        <div className="mt-2 flex flex-wrap gap-1.5">
          {STATUSES.map((option) => (
            <button
              key={option.key}
              data-testid={`bit-edit-status-${option.key}`}
              type="button"
              aria-pressed={option.status === status}
              onClick={() => setStatus(option.status)}
              className={`rounded border px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider transition-colors ${
                option.status === status
                  ? "border-tungsten-500 bg-tungsten-500/10 text-tungsten-300"
                  : "border-ink-700 text-fog-400 hover:border-tungsten-500 hover:text-tungsten-300"
              }`}
            >
              {option.label}
            </button>
          ))}
        </div>
        <FieldError
          testId="bit-edit-status-error"
          message={errors.get("status")}
        />
      </div>

      <div>
        <TagPicker
          screen="bit-edit"
          value={tagIds}
          onChange={setTagIds}
          search={tagSearch}
          onSearchChange={(next) => {
            setTagSearch(next);
            // The complaint under this control is about text left in the box.
            // Touching the box answers it; the next submit re-decides.
            setLocal((prev) => withoutField(prev, "tag_ids"));
          }}
        />
        <FieldError
          testId="bit-edit-tags-error"
          message={fieldErrorFor(errors, "tag_ids")}
        />
      </div>

      {updateBit.isError && serverErrors.size === 0 && (
        <ErrorNote
          error={updateBit.error}
          screen="bit-edit"
          testId="bit-edit-save-error"
        />
      )}

      <div className="flex items-center gap-3 border-t border-ink-800 pt-4">
        <button
          data-testid="bit-edit-submit-button"
          type="submit"
          disabled={updateBit.isPending}
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300 disabled:opacity-50"
        >
          {updateBit.isPending ? "Saving…" : "Save changes"}
        </button>
        <Link
          data-testid="bit-edit-cancel-link"
          to={`/bits/${bit.id}`}
          className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
        >
          Cancel
        </Link>
      </div>
    </form>
  );
}

function MissingBit() {
  return (
    <EmptyState
      headline="No bit with that id."
      direction="Nothing here to edit. The library has everything that exists."
      action={
        <Link
          data-testid="bit-edit-missing-link"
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
      <div className="h-9 rounded bg-ink-900 animate-pulse motion-reduce:animate-none" />
      <div className="h-16 rounded bg-ink-900 animate-pulse motion-reduce:animate-none" />
      <div className="h-9 w-32 rounded bg-ink-900 animate-pulse motion-reduce:animate-none" />
    </div>
  );
}
