import { useState } from "react";
import { ErrorNote } from "../components/ErrorNote";
import type { ExportMode } from "../lib/download";
import { fetchSetlistPDF, saveBlob } from "../lib/download";

// The two documents of spec §4.5. The beat sheet comes first because it is the
// stage artifact — the only part of this app used *during* a set rather than
// before one — and the full text is the rehearsal copy.
const MODES: { mode: ExportMode; label: string; pending: string }[] = [
  { mode: "beats", label: "Beat sheet", pending: "Building…" },
  { mode: "full", label: "Full text", pending: "Building…" },
];

// Downloads a setlist as a PDF. Not a TanStack mutation: there is no cache to
// invalidate and no server state to reconcile — the result is a file the
// browser takes, so the whole lifecycle is this component's own.
export function SetlistExport({ setlistId }: { setlistId: string }) {
  const [pending, setPending] = useState<ExportMode | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [overflowed, setOverflowed] = useState(false);

  async function run(mode: ExportMode) {
    setPending(mode);
    setError(null);
    setOverflowed(false);
    try {
      const pdf = await fetchSetlistPDF(setlistId, mode);
      saveBlob(pdf.blob, pdf.filename);
      setOverflowed(pdf.overflow);
    } catch (err) {
      setError(err);
    } finally {
      setPending(null);
    }
  }

  return (
    <>
      {MODES.map(({ mode, label, pending: pendingLabel }) => (
        <button
          key={mode}
          data-testid={`setlist-export-button-${mode}`}
          type="button"
          // Both are disabled while either is running: they are the same
          // document rendered two ways, and starting the second mid-first
          // means two files landing in an order nothing controls.
          disabled={pending !== null}
          onClick={() => void run(mode)}
          className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300 disabled:opacity-50"
        >
          {pending === mode ? pendingLabel : label}
        </button>
      ))}

      {/* Full width inside the flex-wrap header, so a message never squeezes
          the buttons into a column. */}
      {overflowed && (
        <p
          data-testid="setlist-export-overflow-note"
          className="w-full max-w-[70ch] text-xs leading-relaxed text-alarm-400"
        >
          That beat sheet runs to more than one page, so it is no longer
          glanceable on a stool. Cut bits, or take the full text to read
          instead — the file is downloaded either way.
        </p>
      )}

      {error !== null && (
        <div className="w-full">
          <ErrorNote error={error} screen="setlist" testId="setlist-export-error" />
        </div>
      )}
    </>
  );
}
