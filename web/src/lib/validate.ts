// Mirrors the protovalidate rules in proto/setlist/v1/{bit,tag}.proto. The
// server is the authority; these exist so the user sees the problem before
// the round trip, and so a character counter can go amber before it goes red.
// When a proto constraint changes, change this file in the same commit.
export const LIMITS = {
  titleMin: 1,
  titleMax: 200,
  premiseMax: 500,
  bodyMax: 20_000,
  noteMax: 1_000,
  durationMaxSec: 7_200,
  tagNameMin: 1,
  tagNameMax: 100,
  tagsMax: 50,
  setlistNameMax: 200,
  // A setlist's target is six hours, not a bit's two: setlist.proto caps
  // target_duration_sec at 21600 so a festival day fits.
  setlistTargetMaxSec: 21_600,
  setlistItemNoteMax: 1_000,
  setlistItemsMax: 200,
  venueNameMax: 200,
  venueCityMax: 120,
  venueNotesMax: 5_000,
  // A show's slot shares the setlist target's six-hour ceiling
  // (show.proto slot_duration_sec).
  showSlotMaxSec: 21_600,
  showNotesMax: 5_000,
  logNotesMax: 5_000,
} as const;

// protovalidate's string.max_len counts Unicode code points, not UTF-16 code
// units, so "".length is the wrong number for anything past the BMP: a body
// of 20000 emoji is 40000 in JS and would be refused locally while the server
// accepts it. Spread-iterating a string yields code points.
export function codePoints(value: string): number {
  return [...value].length;
}

export function overLimit(value: string, max: number): boolean {
  return codePoints(value) > max;
}

// The complaint a bit form makes when the tag box still holds text at submit
// time. Tags must pre-exist and are assigned by id (CLAUDE.md), so a word left
// in the box is not a tag and never was — but it looks exactly like one, and
// saving over it silently is what makes tagging feel broken. Both bit forms
// say it identically, hence one sentence in one place.
export function unaddedTag(text: string): string {
  return `“${text.trim()}” is only typed, not added — tap it below to add it, or clear the box.`;
}
