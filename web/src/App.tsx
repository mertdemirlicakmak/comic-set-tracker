import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { NavLink, Navigate, Route, Routes } from "react-router";
import { TokenGate } from "./components/TokenGate";
import { BitBodyPane } from "./screens/BitBodyPane";
import { BitDetailScreen } from "./screens/BitDetailScreen";
import { BitDiffPane } from "./screens/BitDiffPane";
import { BitVersionsPane } from "./screens/BitVersionsPane";
import { CreateBitScreen } from "./screens/CreateBitScreen";
import { CreateSetlistScreen } from "./screens/CreateSetlistScreen";
import { CreateShowScreen } from "./screens/CreateShowScreen";
import { EditBitScreen } from "./screens/EditBitScreen";
import { EditShowScreen } from "./screens/EditShowScreen";
import { LibraryScreen } from "./screens/LibraryScreen";
import { LogShowScreen } from "./screens/LogShowScreen";
import { NewVersionScreen } from "./screens/NewVersionScreen";
import { NotFoundScreen } from "./screens/NotFoundScreen";
import { SetlistBuilderScreen } from "./screens/SetlistBuilderScreen";
import { SetlistsScreen } from "./screens/SetlistsScreen";
import { ShowsScreen } from "./screens/ShowsScreen";
import { StatusPanel } from "./screens/StatusPanel";
import { VenuesScreen } from "./screens/VenuesScreen";
import { useLogQueue, useLogQueueAutoDrain } from "./lib/logQueue";
import { clearToken, getToken, setToken } from "./lib/storage";

// The frame every screen plugs into: token gate in front, one dense dark
// chrome behind it, routes below. The gate stays outside the router on
// purpose — a deep link opened without a token shows the gate and keeps its
// URL, so unlocking lands where the link pointed.
export default function App() {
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

  return <Shell onSignOut={() => setTokenState(null)} />;
}

// Split from App so the log queue's auto-drain only runs behind the gate: a
// drain fired while signed out would send tokenless RPCs and mark a queued
// set rejected for it.
function Shell({ onSignOut }: { onSignOut: () => void }) {
  const queryClient = useQueryClient();
  const queue = useLogQueue();
  useLogQueueAutoDrain();

  const navLink = ({ isActive }: { isActive: boolean }) =>
    `font-mono text-[11px] uppercase tracking-wider transition-colors hover:text-tungsten-300 ${
      isActive ? "text-tungsten-300" : "text-fog-400"
    }`;

  return (
    <div className="min-h-dvh">
      <header className="border-b border-ink-700 px-4">
        <div className="mx-auto flex h-11 max-w-[80rem] items-center gap-3">
          {/* The wordmark and the status link cede the 375px header to the
              five links the phone actually needs — the log flow is the whole
              point of the phone (spec §7.2). */}
          <span className="hidden text-[13px] font-semibold uppercase tracking-[0.32em] text-tungsten-400 sm:block">
            Setlist
          </span>
          <nav className="flex items-center gap-3">
            <NavLink data-testid="app-nav-library" to="/bits" className={navLink}>
              Library
            </NavLink>
            <NavLink
              data-testid="app-nav-setlists"
              to="/setlists"
              className={navLink}
            >
              Setlists
            </NavLink>
            <NavLink data-testid="app-nav-shows" to="/shows" className={navLink}>
              Shows
            </NavLink>
            <NavLink data-testid="app-nav-log" to="/log" className={navLink}>
              Log
              {/* Something written on this phone has not reached the server. */}
              {queue.length > 0 && (
                <span className="ml-1 inline-block size-1.5 rounded-full bg-tungsten-400 align-middle" />
              )}
            </NavLink>
          </nav>

          <NavLink
            data-testid="app-nav-status"
            to="/status"
            className={({ isActive }) =>
              `ml-auto hidden font-mono text-[11px] uppercase tracking-wider transition-colors hover:text-tungsten-300 sm:block ${
                isActive ? "text-tungsten-300" : "text-fog-400"
              }`
            }
          >
            Line check
          </NavLink>
          <button
            data-testid="app-signout-button"
            type="button"
            onClick={() => {
              clearToken();
              queryClient.clear();
              onSignOut();
            }}
            className="ml-auto rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300 sm:ml-0"
          >
            Sign out
          </button>
        </div>
      </header>

      <main className="mx-auto w-full max-w-[80rem] px-4 py-6 sm:px-6">
        <Routes>
          {/* The library is the app's front door (spec §7.1); / is only ever
              a way in. */}
          <Route path="/" element={<Navigate to="/bits" replace />} />
          <Route path="/bits" element={<LibraryScreen />} />
          <Route path="/bits/new" element={<CreateBitScreen />} />
          <Route path="/bits/:bitId" element={<BitDetailScreen />}>
            {/* Panes are nested routes, not local state: the diff tab has to
                survive a reload and a paste into a phone, and ?from/?to only
                mean something with a path to hang them on. */}
            <Route index element={<BitBodyPane />} />
            <Route path="versions" element={<BitVersionsPane />} />
            <Route path="diff" element={<BitDiffPane />} />
          </Route>
          <Route path="/bits/:bitId/edit" element={<EditBitScreen />} />
          <Route path="/bits/:bitId/revise" element={<NewVersionScreen />} />
          <Route path="/setlists" element={<SetlistsScreen />} />
          <Route path="/setlists/new" element={<CreateSetlistScreen />} />
          <Route
            path="/setlists/:setlistId"
            element={<SetlistBuilderScreen />}
          />
          <Route path="/venues" element={<VenuesScreen />} />
          <Route path="/shows" element={<ShowsScreen />} />
          <Route path="/shows/new" element={<CreateShowScreen />} />
          <Route path="/shows/:showId" element={<EditShowScreen />} />
          {/* One tap from anywhere: the nav's Log link IS spec §7.2's
              two-tap budget, with change to spare. */}
          <Route path="/log" element={<LogShowScreen />} />
          <Route path="/status" element={<StatusPanel />} />
          <Route path="*" element={<NotFoundScreen />} />
        </Routes>
      </main>
    </div>
  );
}
