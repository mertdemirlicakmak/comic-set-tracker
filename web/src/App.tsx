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
import { EditBitScreen } from "./screens/EditBitScreen";
import { LibraryScreen } from "./screens/LibraryScreen";
import { NewVersionScreen } from "./screens/NewVersionScreen";
import { NotFoundScreen } from "./screens/NotFoundScreen";
import { SetlistBuilderScreen } from "./screens/SetlistBuilderScreen";
import { SetlistsScreen } from "./screens/SetlistsScreen";
import { StatusPanel } from "./screens/StatusPanel";
import { clearToken, getToken, setToken } from "./lib/storage";

// The frame every screen plugs into: token gate in front, one dense dark
// chrome behind it, routes below. The gate stays outside the router on
// purpose — a deep link opened without a token shows the gate and keeps its
// URL, so unlocking lands where the link pointed.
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
        <div className="mx-auto flex h-11 max-w-[80rem] items-center gap-3">
          <span className="text-[13px] font-semibold uppercase tracking-[0.32em] text-tungsten-400">
            Setlist
          </span>
          <nav className="flex items-center gap-3">
            <NavLink
              data-testid="app-nav-library"
              to="/bits"
              className={({ isActive }) =>
                `font-mono text-[11px] uppercase tracking-wider transition-colors hover:text-tungsten-300 ${
                  isActive ? "text-tungsten-300" : "text-fog-400"
                }`
              }
            >
              Library
            </NavLink>
            <NavLink
              data-testid="app-nav-setlists"
              to="/setlists"
              className={({ isActive }) =>
                `font-mono text-[11px] uppercase tracking-wider transition-colors hover:text-tungsten-300 ${
                  isActive ? "text-tungsten-300" : "text-fog-400"
                }`
              }
            >
              Setlists
            </NavLink>
          </nav>

          <NavLink
            data-testid="app-nav-status"
            to="/status"
            className={({ isActive }) =>
              `ml-auto font-mono text-[11px] uppercase tracking-wider transition-colors hover:text-tungsten-300 ${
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
              setTokenState(null);
            }}
            className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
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
          <Route path="/status" element={<StatusPanel />} />
          <Route path="*" element={<NotFoundScreen />} />
        </Routes>
      </main>
    </div>
  );
}
