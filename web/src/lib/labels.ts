import { Outcome } from "../gen/setlist/v1/common_pb";
import { AudienceSizeBucket, ShowType } from "../gen/setlist/v1/show_pb";
import { RoomType } from "../gen/setlist/v1/venue_pb";

// Human words for the wire enums, in one place. Each list carries a stable
// lowercase `key` for testids and URL params, so a renamed label never
// renames a test hook.

export const ROOM_TYPES = [
  { value: RoomType.CLUB, key: "club", label: "Club" },
  { value: RoomType.BAR, key: "bar", label: "Bar" },
  { value: RoomType.THEATRE, key: "theatre", label: "Theatre" },
  { value: RoomType.OPEN_MIC, key: "open-mic", label: "Open mic" },
  { value: RoomType.CORPORATE, key: "corporate", label: "Corporate" },
  { value: RoomType.OTHER, key: "other", label: "Other" },
] as const;

export const SHOW_TYPES = [
  { value: ShowType.LINEUP, key: "lineup", label: "Lineup" },
  { value: ShowType.SOLO, key: "solo", label: "Solo" },
  { value: ShowType.OPEN_MIC, key: "open-mic", label: "Open mic" },
  { value: ShowType.TAPING, key: "taping", label: "Taping" },
] as const;

// Buckets, not numbers — an honest range beats a fabricated figure
// (spec §4.1). The en dash is a range, not a minus.
export const AUDIENCE_BUCKETS = [
  {
    value: AudienceSizeBucket.AUDIENCE_SIZE_BUCKET_UNDER_20,
    key: "under-20",
    label: "under 20",
  },
  {
    value: AudienceSizeBucket.AUDIENCE_SIZE_BUCKET_20_50,
    key: "20-50",
    label: "20–50",
  },
  {
    value: AudienceSizeBucket.AUDIENCE_SIZE_BUCKET_50_100,
    key: "50-100",
    label: "50–100",
  },
  {
    value: AudienceSizeBucket.AUDIENCE_SIZE_BUCKET_100_250,
    key: "100-250",
    label: "100–250",
  },
  {
    value: AudienceSizeBucket.AUDIENCE_SIZE_BUCKET_OVER_250,
    key: "over-250",
    label: "over 250",
  },
] as const;

export function roomTypeLabel(value: RoomType): string {
  return ROOM_TYPES.find((room) => room.value === value)?.label ?? "—";
}

export function showTypeLabel(value: ShowType): string {
  return SHOW_TYPES.find((type) => type.value === value)?.label ?? "—";
}

export function audienceBucketLabel(value: AudienceSizeBucket): string {
  return AUDIENCE_BUCKETS.find((b) => b.value === value)?.label ?? "—";
}

// The four outcomes a thumb can tap (spec §7.2). CUT is deliberately absent:
// it is derived from not tapping, never chosen (spec §6.5). `selected` is the
// button's lit state. ok/alarm and add/del are reserved pairs (index.css) an
// outcome may not borrow — a bit dying on stage is data, not a fault — so
// the scale runs on temperature instead: killed glows tungsten, worked is
// full fog, soft is dim fog, died goes cold (--color-died-400).
export const OUTCOMES = [
  {
    value: Outcome.KILLED,
    key: "killed",
    label: "Killed",
    selected: "border-tungsten-400 bg-tungsten-400/15 text-tungsten-300",
  },
  {
    value: Outcome.WORKED,
    key: "worked",
    label: "Worked",
    selected: "border-fog-200/80 bg-fog-200/10 text-fog-100",
  },
  {
    value: Outcome.SOFT,
    key: "soft",
    label: "Soft",
    selected: "border-fog-400/60 bg-fog-400/10 text-fog-400",
  },
  {
    value: Outcome.DIED,
    key: "died",
    label: "Died",
    selected: "border-died-400/70 bg-died-400/10 text-died-400",
  },
] as const;

export function outcomeLabel(value: Outcome): string {
  if (value === Outcome.CUT) {
    return "Cut";
  }
  return OUTCOMES.find((outcome) => outcome.value === value)?.label ?? "—";
}
