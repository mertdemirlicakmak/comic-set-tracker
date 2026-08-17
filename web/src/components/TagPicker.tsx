import { useQueryClient } from "@tanstack/react-query";
import { Code } from "@connectrpc/connect";
import { useState } from "react";
import type { Tag } from "../gen/setlist/v1/tag_pb";
import { errorMessage, hasCode } from "../lib/errors";
import { qk, tagListQuery, useCreateTag, useTags } from "../lib/queries";
import { LIMITS } from "../lib/validate";

interface TagPickerProps {
  // The screen segment of every testid this renders. TagPicker is the one
  // component used by three screens at once (library filter, create, edit),
  // so it cannot hardcode the segment and the caller supplies it.
  screen: string;
  value: string[];
  onChange: (next: string[]) => void;
  // The text in the box, owned by the FORM rather than by this component.
  // Typing a tag and then tapping Save is the obvious way to use this control
  // and it used to lose the word silently — the box looks like a committed
  // chip until the bit comes back untagged. The form can only refuse a submit
  // it can see, so the half-finished text lives where the submit does.
  search: string;
  onSearchChange: (next: string) => void;
}

// Tag assignment is a complete-replace list on CreateBit/UpdateBit
// (CLAUDE.md), so this owns the whole set and hands back the whole set.
// Tags must pre-exist, which is why creating one is inline here rather than
// on a screen of its own — being sent elsewhere mid-sentence to invent a word
// is how tag vocabularies end up with "callback" and "call-back".
export function TagPicker({
  screen,
  value,
  onChange,
  search,
  onSearchChange,
}: TagPickerProps) {
  const [createError, setCreateError] = useState<unknown>(null);
  const queryClient = useQueryClient();
  const createTag = useCreateTag();

  // Two hooks, one request while the box is empty: at query "" they share a
  // cache entry. The unfiltered list is what resolves the SELECTED ids to
  // names — a chip whose tag has scrolled out of the current prefix page
  // still has to render as a word.
  const vocabulary = useTags("");
  const query = search.trim();
  const options = useTags(query);

  const names = new Map<string, Tag>();
  for (const tag of vocabulary.data?.tags ?? []) {
    names.set(tag.id, tag);
  }
  for (const tag of options.data?.tags ?? []) {
    names.set(tag.id, tag);
  }

  const selected = new Set(value);
  const listed = options.data?.tags ?? [];
  const suggestions = listed.filter((tag) => !selected.has(tag.id));
  const folded = query.toLowerCase();
  const exists = listed.some((tag) => tag.name.toLowerCase() === folded);
  const full = value.length >= LIMITS.tagsMax;

  function add(tagId: string) {
    if (selected.has(tagId) || full) {
      return;
    }
    onChange([...value, tagId]);
    onSearchChange("");
  }

  async function createAndSelect(name: string) {
    setCreateError(null);
    try {
      const created = await createTag.mutateAsync(name);
      if (created.tag !== undefined) {
        add(created.tag.id);
      }
      return;
    } catch (err) {
      if (!hasCode(err, Code.AlreadyExists)) {
        setCreateError(err);
        return;
      }
      // Someone (or another tab) got there first. The user asked for a tag
      // with this name; they now have one, so find it and select it rather
      // than showing them a collision they did not cause. already_exists
      // cannot carry the winning id — CreateTagResponse has nowhere to put
      // it — hence the re-query.
      await queryClient.invalidateQueries({ queryKey: qk.tagsRoot });
      const page = await queryClient.fetchQuery(tagListQuery(name));
      const match = page.tags.find(
        (tag) => tag.name.toLowerCase() === name.toLowerCase(),
      );
      if (match === undefined) {
        setCreateError(err);
        return;
      }
      add(match.id);
    }
  }

  return (
    <div>
      <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400">
        Tags
      </p>

      {value.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1.5">
          {value.map((tagId) => (
            <span
              key={tagId}
              className="inline-flex items-center gap-1.5 rounded bg-ink-800 py-0.5 pr-1 pl-2 font-mono text-[11px] text-fog-200"
            >
              {names.get(tagId)?.name ?? "unknown tag"}
              <button
                data-testid={`${screen}-tag-remove-${tagId}`}
                type="button"
                aria-label={`Remove ${names.get(tagId)?.name ?? "tag"}`}
                onClick={() => onChange(value.filter((id) => id !== tagId))}
                className="rounded px-1 text-fog-400 transition-colors hover:text-alarm-400"
              >
                ×
              </button>
            </span>
          ))}
        </div>
      )}

      <input
        data-testid={`${screen}-tag-search-input`}
        type="text"
        value={search}
        placeholder={full ? "50 tags is the limit" : "find or add a tag"}
        autoComplete="off"
        disabled={full}
        onChange={(event) => onSearchChange(event.target.value)}
        onKeyDown={(event) => {
          // Enter must never reach an enclosing form: on the create screen
          // that would submit a half-written bit.
          if (event.key !== "Enter") {
            return;
          }
          event.preventDefault();
          if (query === "") {
            return;
          }
          if (suggestions.length > 0) {
            add(suggestions[0].id);
            return;
          }
          if (!exists) {
            void createAndSelect(query);
          }
        }}
        // text-base below `sm` so iOS does not zoom on focus (see TextField).
        className="mt-2 w-full rounded-md border border-ink-700 bg-ink-900 px-3 py-2 text-base text-fog-100 placeholder:text-fog-400/50 focus:border-tungsten-500 focus:outline-none disabled:opacity-50 sm:text-sm"
      />

      <div className="mt-2 flex flex-wrap items-center gap-1.5">
        {suggestions.map((tag) => (
          <button
            key={tag.id}
            data-testid={`${screen}-tag-option-${tag.id}`}
            type="button"
            onClick={() => add(tag.id)}
            className="rounded border border-ink-700 px-2 py-0.5 font-mono text-[11px] text-fog-200 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
          >
            {tag.name}
          </button>
        ))}

        {query !== "" && !exists && !full && (
          <button
            data-testid={`${screen}-tag-create-button`}
            type="button"
            disabled={createTag.isPending}
            onClick={() => void createAndSelect(query)}
            className="rounded border border-tungsten-500/50 px-2 py-0.5 font-mono text-[11px] text-tungsten-300 transition-colors hover:border-tungsten-400 disabled:opacity-50"
          >
            {createTag.isPending ? "adding…" : `+ ${query}`}
          </button>
        )}
      </div>

      {vocabulary.data !== undefined && vocabulary.data.nextPageToken !== "" && (
        <p className="mt-2 font-mono text-[11px] text-fog-400">
          Showing the first 200 tags. Type to narrow.
        </p>
      )}

      {createError !== null && (
        <p className="mt-2 text-xs text-alarm-400">
          {errorMessage(createError)}
        </p>
      )}
    </div>
  );
}
