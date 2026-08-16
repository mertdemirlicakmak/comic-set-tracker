import type { FormEvent } from "react";
import { useState } from "react";
import { ErrorNote } from "../components/ErrorNote";
import { SelectField } from "../components/SelectField";
import { TextField } from "../components/TextField";
import type { Venue } from "../gen/setlist/v1/venue_pb";
import { RoomType } from "../gen/setlist/v1/venue_pb";
import { fieldErrors } from "../lib/errors";
import { ROOM_TYPES } from "../lib/labels";
import { LIMITS, overLimit } from "../lib/validate";

export interface VenueFormValues {
  name: string;
  city: string;
  roomType: RoomType;
  notes: string;
}

// One form for both halves of the venues screen's minimal CRUD: create gets
// no initial venue, edit gets the row's. `screen` prefixes every testid so
// the two mounts (and each edit row) stay distinguishable to a test.
export function VenueForm({
  screen,
  initial,
  pending,
  error,
  submitLabel,
  onSubmit,
  onCancel,
}: {
  screen: string;
  initial?: Venue;
  pending: boolean;
  error: unknown;
  submitLabel: string;
  onSubmit: (values: VenueFormValues) => void;
  onCancel: () => void;
}) {
  const [name, setName] = useState(initial?.name ?? "");
  const [city, setCity] = useState(initial?.city ?? "");
  const [roomType, setRoomType] = useState<RoomType>(
    initial?.roomType ?? RoomType.UNSPECIFIED,
  );
  const [notes, setNotes] = useState(initial?.notes ?? "");
  const [local, setLocal] = useState(new Map<string, string>());

  const serverErrors = fieldErrors(error);
  const errors = new Map([...serverErrors, ...local]);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    const problems = new Map<string, string>();
    if (name.trim() === "") {
      problems.set("name", "A venue needs a name.");
    }
    if (overLimit(name, LIMITS.venueNameMax)) {
      problems.set("name", `Names stop at ${String(LIMITS.venueNameMax)}.`);
    }
    if (city.trim() === "") {
      problems.set("city", "Which city is this room in?");
    }
    if (overLimit(city, LIMITS.venueCityMax)) {
      problems.set("city", `Cities stop at ${String(LIMITS.venueCityMax)}.`);
    }
    if (roomType === RoomType.UNSPECIFIED) {
      problems.set(
        "room_type",
        "Pick a room type — it is what makes size read right later.",
      );
    }
    if (overLimit(notes, LIMITS.venueNotesMax)) {
      problems.set("notes", `Notes stop at ${String(LIMITS.venueNotesMax)}.`);
    }
    setLocal(problems);
    if (problems.size > 0) {
      return;
    }

    onSubmit({
      name: name.trim(),
      city: city.trim(),
      roomType,
      notes: notes.trim(),
    });
  }

  return (
    <form
      data-testid={`${screen}-venue-form`}
      onSubmit={handleSubmit}
      className="space-y-4 rounded-md border border-ink-700 bg-ink-900 p-4"
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label="Name"
          testId={`${screen}-name-input`}
          value={name}
          onChange={setName}
          max={LIMITS.venueNameMax}
          error={errors.get("name")}
        />
        <TextField
          label="City"
          testId={`${screen}-city-input`}
          value={city}
          onChange={setCity}
          max={LIMITS.venueCityMax}
          error={errors.get("city")}
        />
      </div>

      <SelectField
        label="Room type"
        testId={`${screen}-roomtype-select`}
        value={roomType === RoomType.UNSPECIFIED ? "" : String(roomType)}
        onChange={(next) => setRoomType(Number(next) as RoomType)}
        error={errors.get("room_type")}
      >
        <option value="" disabled>
          Pick one…
        </option>
        {ROOM_TYPES.map((room) => (
          <option key={room.key} value={String(room.value)}>
            {room.label}
          </option>
        ))}
      </SelectField>

      <TextField
        label="Notes"
        testId={`${screen}-notes-input`}
        value={notes}
        onChange={setNotes}
        max={LIMITS.venueNotesMax}
        multiline
        rows={3}
        error={errors.get("notes")}
      />

      {error !== undefined && error !== null && serverErrors.size === 0 && (
        <ErrorNote error={error} screen={screen} testId={`${screen}-error-panel`} />
      )}

      <div className="flex items-center gap-3 border-t border-ink-800 pt-3">
        <button
          data-testid={`${screen}-submit-button`}
          type="submit"
          disabled={pending}
          className="rounded-md bg-tungsten-400 px-3 py-1.5 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300 disabled:opacity-50"
        >
          {pending ? "Saving…" : submitLabel}
        </button>
        <button
          data-testid={`${screen}-cancel-button`}
          type="button"
          onClick={onCancel}
          className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
        >
          Cancel
        </button>
      </div>
    </form>
  );
}
