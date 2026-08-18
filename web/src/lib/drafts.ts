// Live save for the two forms where real writing happens: bit-new and
// bit-revise. Every change is mirrored into localStorage and restored on
// mount, so a refresh — or iOS Safari quietly evicting the tab while the
// phone sits in a pocket — hands the words back instead of eating them.
//
// Local on purpose, not a server autosave: a half-written bit cannot pass
// CreateBit's validation yet, the server would turn keystrokes into
// version-history noise, and a show is exactly where the network is worst
// (the log queue exists for the same reason). Single-tab, like the log
// queue and the builder's save state.

export interface NewBitDraft {
  title: string;
  premise: string;
  duration: string;
  body: string;
  tagIds: string[];
  // The tag box's text survives too, for the same reason the submit refuses
  // to leave it behind (see CreateBitScreen): typed-but-unadded is work.
  tagSearch: string;
}

export interface ReviseDraft {
  // The version the edit started from. A draft based on v3 is never
  // restored on top of v4 — silently rewriting a newer body is worse than
  // losing the draft.
  fromVersion: number;
  body: string;
  note: string;
}

const NEW_BIT_KEY = "setlist.newBitDraft";

function reviseKey(bitId: string): string {
  return `setlist.reviseDraft.${bitId}`;
}

// A malformed or old-shape draft is treated as no draft: this parses what a
// past session wrote, and crashing the form over it would lose more than it
// saves.
function load(key: string): Record<string, unknown> | null {
  try {
    const raw = localStorage.getItem(key);
    if (raw === null) {
      return null;
    }
    const parsed: unknown = JSON.parse(raw);
    return typeof parsed === "object" && parsed !== null
      ? (parsed as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
}

function isStringArray(value: unknown): value is string[] {
  return (
    Array.isArray(value) && value.every((item) => typeof item === "string")
  );
}

export function loadNewBitDraft(): NewBitDraft | null {
  const d = load(NEW_BIT_KEY);
  if (
    d === null ||
    typeof d.title !== "string" ||
    typeof d.premise !== "string" ||
    typeof d.duration !== "string" ||
    typeof d.body !== "string" ||
    typeof d.tagSearch !== "string" ||
    !isStringArray(d.tagIds)
  ) {
    return null;
  }
  return {
    title: d.title,
    premise: d.premise,
    duration: d.duration,
    body: d.body,
    tagIds: d.tagIds,
    tagSearch: d.tagSearch,
  };
}

export function saveNewBitDraft(draft: NewBitDraft): void {
  localStorage.setItem(NEW_BIT_KEY, JSON.stringify(draft));
}

export function clearNewBitDraft(): void {
  localStorage.removeItem(NEW_BIT_KEY);
}

// An all-empty form is saved as no draft at all, so backing everything out
// by hand leaves nothing to restore next visit.
export function isEmptyNewBitDraft(draft: NewBitDraft): boolean {
  return (
    draft.title === "" &&
    draft.premise === "" &&
    draft.duration === "" &&
    draft.body === "" &&
    draft.tagIds.length === 0 &&
    draft.tagSearch === ""
  );
}

export function loadReviseDraft(
  bitId: string,
  fromVersion: number,
): ReviseDraft | null {
  const d = load(reviseKey(bitId));
  if (
    d === null ||
    typeof d.fromVersion !== "number" ||
    typeof d.body !== "string" ||
    typeof d.note !== "string"
  ) {
    return null;
  }
  if (d.fromVersion !== fromVersion) {
    // Based on a version that is no longer current: dead, and it stays dead
    // even if this visit writes nothing.
    clearReviseDraft(bitId);
    return null;
  }
  return { fromVersion: d.fromVersion, body: d.body, note: d.note };
}

export function saveReviseDraft(bitId: string, draft: ReviseDraft): void {
  localStorage.setItem(reviseKey(bitId), JSON.stringify(draft));
}

export function clearReviseDraft(bitId: string): void {
  localStorage.removeItem(reviseKey(bitId));
}
