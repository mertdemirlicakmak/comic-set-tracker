import { createClient } from "@connectrpc/connect";
import { BitService } from "../gen/setlist/v1/bit_pb";
import { SetlistService } from "../gen/setlist/v1/setlist_pb";
import { ShowService } from "../gen/setlist/v1/show_pb";
import { TagService } from "../gen/setlist/v1/tag_pb";
import { VenueService } from "../gen/setlist/v1/venue_pb";
import { transport } from "./transport";

// One client per service, built once. The generated clients are stateless
// wrappers over the transport, so a module-level instance is both correct and
// the only way every caller shares the auth interceptor.
export const bitClient = createClient(BitService, transport);
export const setlistClient = createClient(SetlistService, transport);
export const tagClient = createClient(TagService, transport);
export const venueClient = createClient(VenueService, transport);
export const showClient = createClient(ShowService, transport);
