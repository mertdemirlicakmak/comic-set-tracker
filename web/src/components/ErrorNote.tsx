import { Code, ConnectError } from "@connectrpc/connect";
import { errorMessage } from "../lib/errors";

interface ErrorNoteProps {
  error: unknown;
  // The screen segment of the retry button's testid. The panel's own testid
  // is passed whole because a screen can have more than one failing query
  // (the diff pane has two) and each needs its own name.
  screen: string;
  testId: string;
  onRetry?: () => void;
}

// A failed query, said plainly: what the server called it, what it said, and
// the one thing worth trying. Errors do not apologise and are never vague.
export function ErrorNote({ error, screen, testId, onRetry }: ErrorNoteProps) {
  const connect = error instanceof ConnectError ? error : null;
  const code = connect === null ? "unreachable" : Code[connect.code];

  return (
    <div
      data-testid={testId}
      className="rounded-md border border-alarm-400/40 bg-alarm-400/[0.07] px-3 py-2.5"
    >
      <div className="flex items-start gap-3">
        <p className="font-mono text-[11px] font-semibold uppercase tracking-[0.18em] text-alarm-400">
          {code}
        </p>
        {onRetry !== undefined && (
          <button
            data-testid={`${screen}-error-retry-button`}
            type="button"
            onClick={onRetry}
            className="ml-auto rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
          >
            Try again
          </button>
        )}
      </div>
      <p className="mt-1.5 font-mono text-xs break-words text-fog-200">
        {errorMessage(error)}
      </p>
      {connect?.code === Code.Unauthenticated && (
        <p className="mt-2 text-xs leading-relaxed text-fog-400">
          The server rejected the token. Sign out and enter the one the server
          was started with.
        </p>
      )}
    </div>
  );
}
