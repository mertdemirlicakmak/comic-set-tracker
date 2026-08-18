import type { FormEvent } from "react";
import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router";
import { DurationField } from "../components/DurationField";
import { ErrorNote } from "../components/ErrorNote";
import { FieldError } from "../components/FieldError";
import { TagPicker } from "../components/TagPicker";
import { TextField } from "../components/TextField";
import {
  clearNewBitDraft,
  isEmptyNewBitDraft,
  loadNewBitDraft,
  saveNewBitDraft,
} from "../lib/drafts";
import { fieldErrorFor, fieldErrors, withoutField } from "../lib/errors";
import { parseDuration, speechMeter } from "../lib/format";
import { useCreateBit } from "../lib/queries";
import { LIMITS, overLimit, unaddedTag } from "../lib/validate";

// Capturing material, not classifying it: there is no status control here on
// purpose (spec §4.1 — a new bit is a draft). The body is the tall field
// because that is what someone came here to type; everything else is a label
// on it.
export function CreateBitScreen() {
  const navigate = useNavigate();
  const createBit = useCreateBit();

  // Whatever the live save last wrote, read once on mount. A refresh mid-
  // thought lands back here with the words intact.
  const [initial] = useState(loadNewBitDraft);
  const [title, setTitle] = useState(initial?.title ?? "");
  const [premise, setPremise] = useState(initial?.premise ?? "");
  const [duration, setDuration] = useState(initial?.duration ?? "");
  const [body, setBody] = useState(initial?.body ?? "");
  const [tagIds, setTagIds] = useState<string[]>(initial?.tagIds ?? []);
  // The tag box's text lives here so the submit can refuse to leave it behind
  // (see TagPicker) — a typed-but-unadded tag is work, and dropping it was
  // indistinguishable from tagging being broken.
  const [tagSearch, setTagSearch] = useState(initial?.tagSearch ?? "");
  const [restored, setRestored] = useState(initial !== null);
  const [local, setLocal] = useState(new Map<string, string>());

  // Keyed by the proto field path both sides speak, so a local complaint and
  // a server violation land on the same input. Local wins: it is the one the
  // user is looking at, and the mutation is reset on every submit so a
  // server error can never be stale.
  const serverErrors = fieldErrors(createBit.error);
  const errors = new Map([...serverErrors, ...local]);

  // Live save: every change is mirrored to localStorage, cleared only by a
  // successful create or an explicit discard. Backing every field out by
  // hand counts as a discard too.
  useEffect(() => {
    const draft = { title, premise, duration, body, tagIds, tagSearch };
    if (isEmptyNewBitDraft(draft)) {
      clearNewBitDraft();
    } else {
      saveNewBitDraft(draft);
    }
  }, [title, premise, duration, body, tagIds, tagSearch]);

  function discardDraft() {
    setTitle("");
    setPremise("");
    setDuration("");
    setBody("");
    setTagIds([]);
    setTagSearch("");
    setLocal(new Map());
    createBit.reset();
    clearNewBitDraft();
    setRestored(false);
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    createBit.reset();

    const seconds = parseDuration(duration);
    const problems = new Map<string, string>();
    if (title.trim() === "") {
      problems.set("title", "A bit needs a title to be findable.");
    }
    if (overLimit(title, LIMITS.titleMax)) {
      problems.set("title", `Titles stop at ${String(LIMITS.titleMax)}.`);
    }
    if (overLimit(premise, LIMITS.premiseMax)) {
      problems.set("premise", `The premise stops at ${String(LIMITS.premiseMax)}.`);
    }
    if (overLimit(body, LIMITS.bodyMax)) {
      problems.set("body", `The body stops at ${String(LIMITS.bodyMax)}.`);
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

    createBit.mutate(
      {
        title: title.trim(),
        // Present-but-empty is stored as NULL and comes back unset (spec
        // §6.6), so an untouched premise box is simply no premise.
        premise: premise.trim(),
        body,
        estimatedDurationSec: seconds,
        tagIds,
      },
      {
        onSuccess: (response) => {
          clearNewBitDraft();
          if (response.bit !== undefined) {
            navigate(`/bits/${response.bit.id}`, { replace: true });
          }
        },
      },
    );
  }

  return (
    <form
      data-testid="bit-new-form"
      onSubmit={handleSubmit}
      className="max-w-3xl space-y-5"
    >
      <h1 className="text-lg font-semibold text-fog-100">New bit</h1>

      {restored && (
        <p className="font-mono text-[11px] text-fog-400">
          Unsaved draft restored.{" "}
          <button
            data-testid="bit-new-draft-discard-button"
            type="button"
            onClick={discardDraft}
            className="uppercase tracking-wider text-tungsten-300 transition-colors hover:text-tungsten-400"
          >
            Discard it
          </button>
        </p>
      )}

      <TextField
        label="Title"
        testId="bit-new-title-input"
        value={title}
        onChange={setTitle}
        max={LIMITS.titleMax}
        error={errors.get("title")}
      />

      <TextField
        label="Premise"
        testId="bit-new-premise-input"
        value={premise}
        onChange={setPremise}
        max={LIMITS.premiseMax}
        multiline
        rows={2}
        error={errors.get("premise")}
      />

      <DurationField
        testId="bit-new-duration-input"
        value={duration}
        onChange={setDuration}
        error={errors.get("estimated_duration_sec")}
      />

      <TextField
        label="Body"
        testId="bit-new-body-input"
        value={body}
        onChange={setBody}
        max={LIMITS.bodyMax}
        multiline
        rows={16}
        error={errors.get("body")}
        meter={speechMeter(body) ?? undefined}
      />

      <div>
        <TagPicker
          screen="bit-new"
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
          testId="bit-new-tags-error"
          message={fieldErrorFor(errors, "tag_ids")}
        />
      </div>

      {/* Anything the server rejected that no field owns — an unreachable
          server, a token that expired mid-form. */}
      {createBit.isError && serverErrors.size === 0 && (
        <ErrorNote
          error={createBit.error}
          screen="bit-new"
          testId="bit-new-error-panel"
        />
      )}

      <div className="flex items-center gap-3 border-t border-ink-800 pt-4">
        <button
          data-testid="bit-new-submit-button"
          type="submit"
          disabled={createBit.isPending}
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300 disabled:opacity-50"
        >
          {createBit.isPending ? "Creating…" : "Create bit"}
        </button>
        <Link
          data-testid="bit-new-cancel-link"
          to="/bits"
          className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
        >
          Cancel
        </Link>
      </div>
    </form>
  );
}
