import type { Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { getToken } from "./storage";

// Attaches Authorization: Bearer from localStorage to every RPC (spec §8.3).
const auth: Interceptor = (next) => (req) => {
  const token = getToken();
  if (token !== null && token !== "") {
    req.header.set("Authorization", `Bearer ${token}`);
  }
  return next(req);
};

// Same-origin base URL: in dev Vite proxies the /setlist.v1 prefix to the Go
// server; in prod the Go binary serves the SPA itself. One origin, no CORS.
export const transport = createConnectTransport({
  baseUrl: "/",
  interceptors: [auth],
});
