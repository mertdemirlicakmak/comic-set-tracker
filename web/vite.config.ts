import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// Everything that is not the SPA belongs to the Go server: Connect RPC
// paths, the test-only service, health probes, and the PDF export. In dev,
// Vite proxies those prefixes; in prod the Go binary serves the SPA itself,
// so the same-origin paths need no proxy at all.
const apiUrl = process.env.VITE_API_URL ?? "http://localhost:8080";

const apiPrefixes = [
  "/setlist.v1",
  "/setlist.test.v1",
  "/healthz",
  "/readyz",
  "/export",
];

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    // Dev only — prod is the Go binary serving the SPA, no Vite involved.
    // Vite rejects any Host header it was not told about; reaching the dev
    // server from the phone means the tailnet name arrives instead of
    // localhost. The leading dot matches the tailnet and every host in it,
    // so this survives moving between the air and the mini. The tailnet is
    // the only non-loopback route in: nothing here is exposed publicly.
    allowedHosts: [".ts.net"],
    proxy: Object.fromEntries(apiPrefixes.map((prefix) => [prefix, apiUrl])),
  },
});
