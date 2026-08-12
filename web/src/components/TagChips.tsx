import type { Tag } from "../gen/setlist/v1/tag_pb";

// Read-only tag set, in the server's case-folded order (spec §6.6) — never
// re-sorted here, so a bit's tags read the same on every screen. Nothing is
// clickable: filtering by tag is the library's job, and a chip that navigates
// from four different places is four different behaviours to explain.
export function TagChips({ tags }: { tags: Tag[] }) {
  if (tags.length === 0) {
    return null;
  }
  return (
    <span className="inline-flex flex-wrap items-center gap-1">
      {tags.map((tag) => (
        <span
          key={tag.id}
          className="inline-flex items-center rounded bg-ink-800 px-1.5 py-0.5 font-mono text-[10px] text-fog-200"
        >
          {tag.name}
        </span>
      ))}
    </span>
  );
}
