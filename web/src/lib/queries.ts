import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import type { BitStatus } from "../gen/setlist/v1/bit_pb";
import type { AudienceSizeBucket, ShowType } from "../gen/setlist/v1/show_pb";
import type { RoomType } from "../gen/setlist/v1/venue_pb";
import { bitClient, setlistClient, showClient, tagClient, venueClient } from "./clients";
import { newIdempotencyKey } from "./format";

// Server state lives here and nowhere else: the screens are renderers (spec
// §7.3). Every RPC a feature screen makes goes through one of these hooks, so
// there is exactly one place to look when a list refuses to refresh.
//
// Invalidation is one rule, deliberately blunt: every bit mutation
// invalidates ["bits"], every tag mutation invalidates ["tags"], and nothing
// ever invalidates ["diffs"]. No setQueryData patching — a refetch is one
// cheap RPC on a single-user app, and a hand-patched cache is a second source
// of truth that drifts. No optimistic updates either; spec §7.2 reserves
// those for the show log, where the network is a phone in a basement.

// AIP-158 default (spec §6.1) and the protovalidate cap. The lists that ask
// for the cap are the ones with no pagination UI: 200 versions or 200 tags is
// past the point where a scrolling list is the answer anyway.
const LIST_PAGE_SIZE = 50;
const MAX_PAGE_SIZE = 200;

export interface BitFilter {
  status: BitStatus;
  tagIds: string[];
  includeArchived: boolean;
}

export const qk = {
  bitsRoot: ["bits"] as const,
  // Tag ids are sorted into the key: {a,b} and {b,a} are the same filter and
  // must not be two cache entries that each look stale to the other.
  bitList: (filter: BitFilter) =>
    [
      "bits",
      "list",
      filter.status,
      [...filter.tagIds].sort(),
      filter.includeArchived,
    ] as const,
  bit: (bitId: string) => ["bits", "detail", bitId] as const,
  bitVersions: (bitId: string) => ["bits", "versions", bitId] as const,
  // Diffs live at their own root, not under ["bits"]: a BitVersion is
  // immutable, so a diff between two version ids can never change, and it
  // must never be swept up by a bit mutation's invalidation.
  diff: (bitId: string, fromId: string, toId: string) =>
    ["diffs", bitId, fromId, toId] as const,
  tagsRoot: ["tags"] as const,
  tagList: (query: string) => ["tags", "list", query] as const,
  setlistsRoot: ["setlists"] as const,
  // undefined is the three-state filter's "both kinds", and it has to be a
  // distinct key from true and false or the unfiltered list would read a
  // filtered one's cache.
  setlistList: (isTemplate: boolean | undefined) =>
    ["setlists", "list", isTemplate ?? "any"] as const,
  setlist: (setlistId: string) => ["setlists", "detail", setlistId] as const,
  venuesRoot: ["venues"] as const,
  venueList: ["venues", "list"] as const,
  showsRoot: ["shows"] as const,
  showList: ["shows", "list"] as const,
  // The log flow's prefill: shows whose civil date is the phone's today.
  // Keyed by that date so a session left open past midnight refetches
  // tomorrow's answer instead of serving yesterday's.
  showsOnDate: (date: string) => ["shows", "on-date", date] as const,
  show: (showId: string) => ["shows", "detail", showId] as const,
};

// Exported as options rather than only as a hook because TagPicker's
// already_exists recovery has to fetch this list imperatively, and going
// through queryClient.fetchQuery with the same key keeps one cache entry
// instead of two.
export function tagListQuery(query: string) {
  return {
    queryKey: qk.tagList(query),
    queryFn: () => tagClient.listTags({ query, pageSize: MAX_PAGE_SIZE }),
  };
}

export function useBitList(filter: BitFilter) {
  return useInfiniteQuery({
    queryKey: qk.bitList(filter),
    queryFn: ({ pageParam }) =>
      bitClient.listBits({
        pageSize: LIST_PAGE_SIZE,
        pageToken: pageParam,
        status: filter.status,
        tagIds: filter.tagIds,
        includeArchived: filter.includeArchived,
      }),
    initialPageParam: "",
    // An empty next_page_token is the end of the list (spec §6.1). Returning
    // undefined is what turns hasNextPage off.
    getNextPageParam: (last) =>
      last.nextPageToken === "" ? undefined : last.nextPageToken,
  });
}

export function useBit(bitId: string) {
  return useQuery({
    queryKey: qk.bit(bitId),
    queryFn: () => bitClient.getBit({ bitId }),
  });
}

// Asks for the cap in one call: the versions pane is a picker, not a feed,
// and pagination inside it would break the from/to selection. The caller
// renders a note when next_page_token comes back non-empty — a list that
// silently drops rows is a bug report.
export function useBitVersions(bitId: string) {
  return useQuery({
    queryKey: qk.bitVersions(bitId),
    queryFn: () =>
      bitClient.listBitVersions({ bitId, pageSize: MAX_PAGE_SIZE }),
  });
}

export function useBitDiff(bitId: string, fromId: string, toId: string) {
  return useQuery({
    queryKey: qk.diff(bitId, fromId, toId),
    queryFn: () =>
      bitClient.diffBitVersions({
        bitId,
        fromVersionId: fromId,
        toVersionId: toId,
      }),
    // Both versions are immutable, so this answer is immutable too.
    staleTime: Infinity,
    // The diff pane mounts before it has picked a pair — on a bare
    // /bits/:id/diff it seeds ?from/?to from the two newest versions — and an
    // empty version id is an invalid_argument, not a diff.
    enabled: fromId !== "" && toId !== "",
  });
}

export function useTags(query: string) {
  return useQuery(tagListQuery(query));
}

export interface CreateBitInput {
  title: string;
  premise?: string;
  body: string;
  estimatedDurationSec: number;
  tagIds: string[];
}

export function useCreateBit() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateBitInput) =>
      bitClient.createBit({ ...input, idempotencyKey: newIdempotencyKey() }),
    // Returned, not fired and forgotten: the mutation stays pending until the
    // library is refetched, so the screen that navigates on success lands on
    // a list that already has the new bit in it.
    onSuccess: () => queryClient.invalidateQueries({ queryKey: qk.bitsRoot }),
  });
}

// Absent fields are left alone; a present premise of "" clears it
// (bit.proto). tag_ids is a complete replace, always sent (CLAUDE.md).
export interface UpdateBitInput {
  title?: string;
  premise?: string;
  estimatedDurationSec?: number;
  status?: BitStatus;
  tagIds: string[];
}

export function useUpdateBit(bitId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: UpdateBitInput) =>
      bitClient.updateBit({
        ...input,
        bitId,
        idempotencyKey: newIdempotencyKey(),
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: qk.bitsRoot }),
  });
}

export function useArchiveBit(bitId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () =>
      bitClient.archiveBit({ bitId, idempotencyKey: newIdempotencyKey() }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: qk.bitsRoot }),
  });
}

export interface CreateBitVersionInput {
  body: string;
  note?: string;
}

export function useCreateBitVersion(bitId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateBitVersionInput) =>
      bitClient.createBitVersion({
        ...input,
        bitId,
        idempotencyKey: newIdempotencyKey(),
      }),
    // ["bits"] covers the version list too: it is keyed ["bits", "versions",
    // id], and current_version_id has just moved on the bit itself.
    onSuccess: () => queryClient.invalidateQueries({ queryKey: qk.bitsRoot }),
  });
}

// Asks for the cap in one call. The builder's picker is a picker, not a feed,
// and ListBits has no title filter on the wire — narrowing happens in the
// browser over what this returns, and the picker says so when there is more.
export function usePickerBits() {
  return useQuery({
    queryKey: ["bits", "picker"] as const,
    queryFn: () =>
      bitClient.listBits({ pageSize: MAX_PAGE_SIZE, includeArchived: false }),
  });
}

export function useSetlists(isTemplate?: boolean) {
  return useInfiniteQuery({
    queryKey: qk.setlistList(isTemplate),
    queryFn: ({ pageParam }) =>
      setlistClient.listSetlists({
        pageSize: LIST_PAGE_SIZE,
        pageToken: pageParam,
        isTemplate,
      }),
    initialPageParam: "",
    getNextPageParam: (last) =>
      last.nextPageToken === "" ? undefined : last.nextPageToken,
  });
}

export function useSetlist(setlistId: string) {
  return useQuery({
    queryKey: qk.setlist(setlistId),
    queryFn: () => setlistClient.getSetlist({ setlistId }),
    // The log flow mounts before its prefill has resolved to an id; an empty
    // id is an invalid_argument, not a setlist.
    enabled: setlistId !== "",
  });
}

export interface CreateSetlistInput {
  name: string;
  targetDurationSec: number;
  isTemplate: boolean;
}

export function useCreateSetlist() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateSetlistInput) =>
      setlistClient.createSetlist({
        ...input,
        idempotencyKey: newIdempotencyKey(),
      }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: qk.setlistsRoot }),
  });
}

// Absent fields are left alone. Every one of these bumps the setlist's
// version, which is why the builder feeds the response's version straight back
// into the reorder it does next (spec §6.4).
export interface UpdateSetlistInput {
  name?: string;
  targetDurationSec?: number;
  isTemplate?: boolean;
}

export function useUpdateSetlist(setlistId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: UpdateSetlistInput) =>
      setlistClient.updateSetlist({
        ...input,
        setlistId,
        idempotencyKey: newIdempotencyKey(),
      }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: qk.setlistsRoot }),
  });
}

export function useDeleteSetlist() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (setlistId: string) =>
      setlistClient.deleteSetlist({
        setlistId,
        idempotencyKey: newIdempotencyKey(),
      }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: qk.setlistsRoot }),
  });
}

export function useDuplicateSetlist() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (setlistId: string) =>
      setlistClient.duplicateSetlist({
        setlistId,
        idempotencyKey: newIdempotencyKey(),
      }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: qk.setlistsRoot }),
  });
}

// A plain shape, not the generated ReorderSetlistItem: the client takes an
// init shape, and requiring the message type would make every call site
// build a $typeName it does not care about.
export interface ReorderItemInput {
  bitId: string;
  note?: string;
}

export interface ReorderInput {
  items: ReorderItemInput[];
  expectedVersion: number;
}

// Membership and ordering are the same call — a full ordered replace
// (CLAUDE.md, spec §6.4). The builder awaits this rather than firing and
// forgetting: the response carries the version its next call must send.
export function useReorderSetlist(setlistId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: ReorderInput) =>
      setlistClient.reorderSetlist({
        ...input,
        setlistId,
        idempotencyKey: newIdempotencyKey(),
      }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: qk.setlistsRoot }),
  });
}

export function useCreateTag() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (name: string) =>
      tagClient.createTag({ name, idempotencyKey: newIdempotencyKey() }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: qk.tagsRoot }),
  });
}

// Asks for the cap in one call: venues are the show form's picker vocabulary
// and the venues screen's whole list — a comic plays dozens of rooms, not
// thousands. Both screens note it when next_page_token says there is more.
export function useVenues() {
  return useQuery({
    queryKey: qk.venueList,
    queryFn: () => venueClient.listVenues({ pageSize: MAX_PAGE_SIZE }),
  });
}

export interface CreateVenueInput {
  name: string;
  city: string;
  roomType: RoomType;
  notes?: string;
}

export function useCreateVenue() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateVenueInput) =>
      venueClient.createVenue({ ...input, idempotencyKey: newIdempotencyKey() }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: qk.venuesRoot }),
  });
}

// The edit form sends every field: name and city are always present, and a
// present-but-empty notes clears them (venue.proto).
export interface UpdateVenueInput {
  name: string;
  city: string;
  roomType: RoomType;
  notes: string;
}

export function useUpdateVenue(venueId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: UpdateVenueInput) =>
      venueClient.updateVenue({
        ...input,
        venueId,
        idempotencyKey: newIdempotencyKey(),
      }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: qk.venuesRoot }),
  });
}

export function useShows() {
  return useInfiniteQuery({
    queryKey: qk.showList,
    queryFn: ({ pageParam }) =>
      showClient.listShows({ pageSize: LIST_PAGE_SIZE, pageToken: pageParam }),
    initialPageParam: "",
    getNextPageParam: (last) =>
      last.nextPageToken === "" ? undefined : last.nextPageToken,
  });
}

// from == to == the given civil date: the log flow's "tonight" (spec §7.2).
export function useShowsOnDate(date: string, enabled = true) {
  return useQuery({
    queryKey: qk.showsOnDate(date),
    queryFn: () =>
      showClient.listShows({
        pageSize: LIST_PAGE_SIZE,
        fromDate: date,
        toDate: date,
      }),
    enabled,
  });
}

export function useShow(showId: string, enabled = true) {
  return useQuery({
    queryKey: qk.show(showId),
    queryFn: () => showClient.getShow({ showId }),
    enabled,
  });
}

export interface CreateShowInput {
  venueId: string;
  setlistId?: string;
  date: string;
  showType: ShowType;
  slotDurationSec: number;
  audienceSizeBucket?: AudienceSizeBucket;
  notes?: string;
}

export function useCreateShow() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateShowInput) =>
      showClient.createShow({ ...input, idempotencyKey: newIdempotencyKey() }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: qk.showsRoot }),
  });
}

// The edit form sends everything it shows. setlistId stays absent when no
// setlist is chosen — detaching is not supported in v1 (show.proto) — while
// audienceSizeBucket is always sent because UNSPECIFIED is how it clears,
// and a present-but-empty notes clears the notes.
export interface UpdateShowInput {
  venueId: string;
  setlistId?: string;
  date: string;
  showType: ShowType;
  slotDurationSec: number;
  audienceSizeBucket: AudienceSizeBucket;
  notes: string;
}

export function useUpdateShow(showId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: UpdateShowInput) =>
      showClient.updateShow({
        ...input,
        showId,
        idempotencyKey: newIdempotencyKey(),
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: qk.showsRoot }),
  });
}

// Deleting a show is refused once it has been logged (show.proto), so the
// screen only offers it while show.logged is false — this hook is the second
// half of that rule, not the only one.
export function useDeleteShow(showId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () =>
      showClient.deleteShow({ showId, idempotencyKey: newIdempotencyKey() }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: qk.showsRoot }),
  });
}

// Asks for the cap in one call: the show form's setlist picker and the shows
// list's id→name lookup both want the whole vocabulary, not a feed. Shares
// the ["setlists"] root so every setlist mutation sweeps it too.
export function useSetlistOptions() {
  return useQuery({
    queryKey: ["setlists", "options"] as const,
    queryFn: () => setlistClient.listSetlists({ pageSize: MAX_PAGE_SIZE }),
  });
}
