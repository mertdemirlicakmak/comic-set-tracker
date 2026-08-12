import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import App from "./App";
import "./index.css";

// One user, one machine, a server on the same LAN: nothing here is racing
// anyone else, so a failed call is shown rather than retried three times
// behind a spinner, and a window regaining focus is not news.
//
// The mutation line states the v5 default (retries are already 0) instead of
// changing it — a mutation that retries itself is a second write nobody
// asked for, and idempotency_key is unenforced in v1 (spec §6.1).
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: false,
      refetchOnWindowFocus: false,
    },
    mutations: {
      retry: false,
    },
  },
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
);
