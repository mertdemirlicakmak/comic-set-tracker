import type { FormEvent } from "react";
import { useState } from "react";
import { Link } from "react-router";
import { DateField } from "../components/DateField";
import { DurationField } from "../components/DurationField";
import { ErrorNote } from "../components/ErrorNote";
import { SelectField } from "../components/SelectField";
import { TextField } from "../components/TextField";
import type { AudienceSizeBucket, Show, ShowType } from "../gen/setlist/v1/show_pb";
import { fieldErrors } from "../lib/errors";
import {
  formatDuration,
  parseDuration,
  todayCivilDate,
} from "../lib/format";
import { AUDIENCE_BUCKETS, SHOW_TYPES } from "../lib/labels";
import { useSetlistOptions, useVenues } from "../lib/queries";
import { LIMITS, overLimit } from "../lib/validate";

export interface ShowFormValues {
  venueId: string;
  // "" when no setlist is chosen; the screens translate that to absent.
  setlistId: string;
  date: string;
  showType: ShowType;
  slotDurationSec: number;
  // UNSPECIFIED when the bucket is left honest-blank (spec §4.1).
  audienceSizeBucket: AudienceSizeBucket;
  notes: string;
}

// Create and edit are the same fields with different verbs, so one form.
// Everything here is an afternoon decision (spec §4.1) — venue, slot, room
// size — recorded now precisely so the night's log flow is nothing but taps.
export function ShowForm({
  screen,
  initial,
  pending,
  error,
  submitLabel,
  onSubmit,
}: {
  screen: string;
  initial?: Show;
  pending: boolean;
  error: unknown;
  submitLabel: string;
  onSubmit: (values: ShowFormValues) => void;
}) {
  const venues = useVenues();
  const setlists = useSetlistOptions();

  const [venueId, setVenueId] = useState(initial?.venueId ?? "");
  const [setlistId, setSetlistId] = useState(initial?.setlistId ?? "");
  const [date, setDate] = useState(initial?.date ?? todayCivilDate());
  const [showType, setShowType] = useState<number>(initial?.showType ?? 0);
  const [slot, setSlot] = useState(
    initial === undefined || initial.slotDurationSec === 0
      ? ""
      : formatDuration(initial.slotDurationSec),
  );
  const [bucket, setBucket] = useState<number>(
    initial?.audienceSizeBucket ?? 0,
  );
  const [notes, setNotes] = useState(initial?.notes ?? "");
  const [local, setLocal] = useState(new Map<string, string>());

  const serverErrors = fieldErrors(error);
  const errors = new Map([...serverErrors, ...local]);

  const venueRows = venues.data?.venues ?? [];
  const setlistRows = setlists.data?.setlists ?? [];
  const sets = setlistRows.filter((s) => !s.isTemplate);
  const templates = setlistRows.filter((s) => s.isTemplate);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    const seconds = parseDuration(slot, LIMITS.showSlotMaxSec);
    const problems = new Map<string, string>();
    if (venueId === "") {
      problems.set("venue_id", "A show happens somewhere. Pick the room.");
    }
    if (date === "") {
      problems.set("date", "A show happens on a date.");
    }
    if (showType === 0) {
      problems.set("show_type", "What kind of show is this?");
    }
    if (seconds === null) {
      problems.set(
        "slot_duration_sec",
        "The slot reads as mm:ss, up to 360:00 — 1.30 and 1,30 work too. Leave it empty if it is open-ended.",
      );
    }
    if (overLimit(notes, LIMITS.showNotesMax)) {
      problems.set("notes", `Notes stop at ${String(LIMITS.showNotesMax)}.`);
    }
    setLocal(problems);
    if (problems.size > 0 || seconds === null) {
      return;
    }

    onSubmit({
      venueId,
      setlistId,
      date,
      showType: showType as ShowType,
      slotDurationSec: seconds,
      audienceSizeBucket: bucket as AudienceSizeBucket,
      notes: notes.trim(),
    });
  }

  return (
    <form
      data-testid={`${screen}-show-form`}
      onSubmit={handleSubmit}
      className="max-w-2xl space-y-5"
    >
      <SelectField
        label="Venue"
        testId={`${screen}-venue-select`}
        value={venueId}
        onChange={setVenueId}
        error={errors.get("venue_id")}
      >
        <option value="" disabled>
          {venues.isPending ? "Loading rooms…" : "Pick a room…"}
        </option>
        {venueRows.map((venue) => (
          <option key={venue.id} value={venue.id}>
            {venue.name} — {venue.city}
          </option>
        ))}
      </SelectField>
      {venues.isSuccess && venueRows.length === 0 && (
        <p className="-mt-3 font-mono text-[11px] text-fog-400">
          No rooms yet.{" "}
          <Link
            data-testid={`${screen}-venues-link`}
            to="/venues"
            className="text-tungsten-300 transition-colors hover:text-tungsten-400"
          >
            Add the venue first
          </Link>{" "}
          — a show cannot exist without one.
        </p>
      )}

      <div className="flex flex-wrap gap-5">
        <DateField
          label="Date"
          testId={`${screen}-date-input`}
          value={date}
          onChange={setDate}
          error={errors.get("date")}
        />
        <DurationField
          label="Slot"
          hint="mm:ss — 1:30, 1.30 and 1,30 all work, up to 360:00"
          testId={`${screen}-slot-input`}
          value={slot}
          onChange={setSlot}
          maxSec={LIMITS.showSlotMaxSec}
          error={errors.get("slot_duration_sec")}
        />
      </div>

      <div className="grid gap-5 sm:grid-cols-2">
        <SelectField
          label="Show type"
          testId={`${screen}-type-select`}
          value={showType === 0 ? "" : String(showType)}
          onChange={(next) => setShowType(Number(next))}
          error={errors.get("show_type")}
        >
          <option value="" disabled>
            Pick one…
          </option>
          {SHOW_TYPES.map((type) => (
            <option key={type.key} value={String(type.value)}>
              {type.label}
            </option>
          ))}
        </SelectField>

        <SelectField
          label="Room size"
          testId={`${screen}-audience-select`}
          value={bucket === 0 ? "" : String(bucket)}
          onChange={(next) => setBucket(next === "" ? 0 : Number(next))}
          hint="A range, not a count — you will not count the room."
          error={errors.get("audience_size_bucket")}
        >
          <option value="">not recorded</option>
          {AUDIENCE_BUCKETS.map((b) => (
            <option key={b.key} value={String(b.value)}>
              {b.label}
            </option>
          ))}
        </SelectField>
      </div>

      <SelectField
        label="Planned setlist"
        testId={`${screen}-setlist-select`}
        value={setlistId}
        onChange={setSetlistId}
        hint={
          initial?.setlistId !== undefined
            ? "Attached before logging; it can change but not detach (v1)."
            : "Attach it now or any time before logging — it is what the log prefills."
        }
        error={errors.get("setlist_id")}
      >
        {/* Once attached, no way back to none: detaching is not supported in
            v1 (show.proto), so the empty option only exists while empty. */}
        {initial?.setlistId === undefined && (
          <option value="">none yet</option>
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

      <TextField
        label="Notes"
        testId={`${screen}-notes-input`}
        value={notes}
        onChange={setNotes}
        max={LIMITS.showNotesMax}
        multiline
        rows={3}
        error={errors.get("notes")}
      />

      {error !== undefined && error !== null && serverErrors.size === 0 && (
        <ErrorNote
          error={error}
          screen={screen}
          testId={`${screen}-error-panel`}
        />
      )}

      <div className="flex items-center gap-3 border-t border-ink-800 pt-4">
        <button
          data-testid={`${screen}-submit-button`}
          type="submit"
          disabled={pending}
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300 disabled:opacity-50"
        >
          {pending ? "Saving…" : submitLabel}
        </button>
        <Link
          data-testid={`${screen}-cancel-link`}
          to="/shows"
          className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
        >
          Cancel
        </Link>
      </div>
    </form>
  );
}
