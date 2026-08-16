import { useState } from "react";
import { Link } from "react-router";
import { EmptyState } from "../components/EmptyState";
import { ErrorNote } from "../components/ErrorNote";
import type { Venue } from "../gen/setlist/v1/venue_pb";
import { roomTypeLabel } from "../lib/labels";
import { useCreateVenue, useUpdateVenue, useVenues } from "../lib/queries";
import { VenueForm } from "./VenueForm";

// Minimal CRUD, spec §7.1 — and there is no DeleteVenue on the wire, so this
// screen offers exactly what exists: list, add, correct. Forms are inline
// rather than routed; a venue is two fields and a kind, not a destination.
export function VenuesScreen() {
  const venues = useVenues();
  const createVenue = useCreateVenue();
  const [creating, setCreating] = useState(false);
  // At most one row edits at a time — a second Edit tap moves the form.
  const [editingId, setEditingId] = useState<string | null>(null);

  const rows = venues.data?.venues ?? [];

  return (
    <div className="max-w-3xl space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <div className="flex items-baseline gap-3">
          <h1 className="text-lg font-semibold text-fog-100">Venues</h1>
          <p
            data-testid="venues-result-count"
            className="font-mono text-[11px] tabular-nums text-fog-400"
          >
            {venues.isPending
              ? "counting…"
              : venues.isError
                ? "—"
                : `${String(rows.length)} ${rows.length === 1 ? "room" : "rooms"}`}
          </p>
        </div>
        <div className="flex items-center gap-3">
          <Link
            data-testid="venues-shows-link"
            to="/shows"
            className="font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:text-tungsten-300"
          >
            Shows
          </Link>
          <button
            data-testid="venues-new-button"
            type="button"
            onClick={() => {
              setCreating(true);
              setEditingId(null);
            }}
            className="rounded-md bg-tungsten-400 px-3 py-1.5 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
          >
            New venue
          </button>
        </div>
      </div>

      {creating && (
        <VenueForm
          screen="venues-new"
          pending={createVenue.isPending}
          error={createVenue.error}
          submitLabel="Add venue"
          onSubmit={(values) => {
            createVenue.mutate(
              {
                name: values.name,
                city: values.city,
                roomType: values.roomType,
                // Present-but-empty is stored as NULL (spec §6.6); omitting
                // it says the same thing without relying on that.
                notes: values.notes === "" ? undefined : values.notes,
              },
              { onSuccess: () => setCreating(false) },
            );
          }}
          onCancel={() => {
            createVenue.reset();
            setCreating(false);
          }}
        />
      )}

      {venues.isPending && (
        <div className="h-28 rounded bg-ink-800/60 animate-pulse motion-reduce:animate-none" />
      )}

      {venues.isError && (
        <ErrorNote
          error={venues.error}
          screen="venues"
          testId="venues-error-panel"
          onRetry={() => void venues.refetch()}
        />
      )}

      {venues.isSuccess && rows.length === 0 && !creating && (
        <EmptyState
          headline="No rooms yet."
          direction="A show needs a venue before it can go on the books. Add the rooms you play — name, city, and what kind of room it is."
          action={
            <button
              data-testid="venues-empty-create-button"
              type="button"
              onClick={() => setCreating(true)}
              className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
            >
              Add the first room
            </button>
          }
        />
      )}

      {rows.length > 0 && (
        <ul className="-mx-3 divide-y divide-ink-800 border-y border-ink-800">
          {rows.map((venue) => (
            <VenueRow
              key={venue.id}
              venue={venue}
              editing={editingId === venue.id}
              onEdit={() => {
                setEditingId(venue.id);
                setCreating(false);
              }}
              onClose={() => setEditingId(null)}
            />
          ))}
        </ul>
      )}

      {/* A list that silently stops at the cap would send someone hunting
          for a room that is there. */}
      {venues.data !== undefined && venues.data.nextPageToken !== "" && (
        <p className="font-mono text-[11px] text-fog-400">
          Showing the first 200 venues; the rest exist but this screen cannot
          reach them yet.
        </p>
      )}
    </div>
  );
}

function VenueRow({
  venue,
  editing,
  onEdit,
  onClose,
}: {
  venue: Venue;
  editing: boolean;
  onEdit: () => void;
  onClose: () => void;
}) {
  const updateVenue = useUpdateVenue(venue.id);

  return (
    <li className="px-3 py-3">
      <div className="flex items-baseline gap-3">
        <div className="min-w-0 flex-1">
          <p className="truncate text-[15px] font-medium text-fog-100">
            {venue.name}
          </p>
          <p className="mt-0.5 font-mono text-[11px] text-fog-400">
            {venue.city} · {roomTypeLabel(venue.roomType).toLowerCase()}
          </p>
          {venue.notes !== undefined && !editing && (
            <p className="mt-1 line-clamp-2 text-xs leading-relaxed text-fog-400">
              {venue.notes}
            </p>
          )}
        </div>
        {!editing && (
          <button
            data-testid={`venues-edit-button-${venue.id}`}
            type="button"
            onClick={onEdit}
            className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
          >
            Edit
          </button>
        )}
      </div>

      {editing && (
        <div className="mt-3">
          <VenueForm
            screen={`venues-edit-${venue.id}`}
            initial={venue}
            pending={updateVenue.isPending}
            error={updateVenue.error}
            submitLabel="Save venue"
            onSubmit={(values) => {
              // The edit sends everything it shows; an emptied notes box is
              // a present empty string, which clears (venue.proto).
              updateVenue.mutate(values, { onSuccess: onClose });
            }}
            onCancel={() => {
              updateVenue.reset();
              onClose();
            }}
          />
        </div>
      )}
    </li>
  );
}
