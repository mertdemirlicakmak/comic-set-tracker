import { BitStatus } from "../gen/setlist/v1/bit_pb";

// Status is a statement about the material; archival is a statement about
// visibility (spec §4.1). They are orthogonal, so they are two chips, and
// ARCHIVED is the loud one because it is the state with no way back in v1.
const tone: Record<BitStatus, string> = {
  [BitStatus.UNSPECIFIED]: "border-ink-700 text-fog-400",
  [BitStatus.DRAFT]: "border-ink-700 text-fog-400",
  [BitStatus.ACTIVE]: "border-tungsten-500/50 text-tungsten-300",
  [BitStatus.RETIRED]: "border-ink-700 text-fog-400/70",
};

const label: Record<BitStatus, string> = {
  [BitStatus.UNSPECIFIED]: "unknown",
  [BitStatus.DRAFT]: "draft",
  [BitStatus.ACTIVE]: "active",
  [BitStatus.RETIRED]: "retired",
};

const chip =
  "inline-flex items-center rounded border px-1.5 py-0.5 font-mono text-[10px] uppercase tracking-[0.18em]";

export function StatusChip({
  status,
  archived = false,
}: {
  status: BitStatus;
  archived?: boolean;
}) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className={`${chip} ${tone[status]}`}>{label[status]}</span>
      {archived && (
        <span className={`${chip} border-alarm-400/50 text-alarm-400`}>
          archived
        </span>
      )}
    </span>
  );
}
