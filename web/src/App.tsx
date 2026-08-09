import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { StatusPanel } from "./components/StatusPanel";
import { TokenGate } from "./components/TokenGate";
import { clearToken, getToken, setToken } from "./lib/storage";

// Milestone-0 shell: token gate in front, then a dense dark frame the
// milestone-1 screens plug into. No router, no state library — on purpose.
export default function App() {
  const queryClient = useQueryClient();
  const [token, setTokenState] = useState<string | null>(() => getToken());

  if (token === null) {
    return (
      <TokenGate
        onSubmit={(value) => {
          setToken(value);
          setTokenState(value);
        }}
      />
    );
  }

  return (
    <div className="min-h-dvh">
      <header className="border-b border-ink-700 px-4">
        <div className="mx-auto flex h-11 max-w-3xl items-center gap-3">
          <span className="text-[13px] font-semibold uppercase tracking-[0.32em] text-tungsten-400">
            Setlist
          </span>
          <span className="hidden font-mono text-[11px] text-fog-400 sm:inline">
            shell &middot; milestone 0
          </span>
          <button
            data-testid="status-signout-button"
            type="button"
            onClick={() => {
              clearToken();
              queryClient.clear();
              setTokenState(null);
            }}
            className="ml-auto rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
          >
            Sign out
          </button>
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-4 py-8">
        <StatusPanel />
      </main>
    </div>
  );
}
