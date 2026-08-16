import type { FormEvent } from "react";
import { useState } from "react";

interface TokenGateProps {
  onSubmit: (token: string) => void;
}

// First-visit door (spec §8.3): asks for the server's bearer token and hands
// it up to App, which stores it and opens the shell.
export function TokenGate({ onSubmit }: TokenGateProps) {
  const [value, setValue] = useState("");

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const token = value.trim();
    if (token === "") {
      return;
    }
    onSubmit(token);
  }

  return (
    <main className="flex min-h-dvh items-center justify-center px-4">
      <form
        data-testid="login-token-form"
        onSubmit={handleSubmit}
        className="w-full max-w-sm"
      >
        <p className="text-[13px] font-semibold uppercase tracking-[0.32em] text-tungsten-400">
          Setlist
        </p>
        <h1 className="mt-5 text-lg font-semibold text-fog-100">
          This room is locked.
        </h1>
        <p className="mt-1 text-sm leading-relaxed text-fog-400">
          Paste the server&rsquo;s auth token to open it. The token stays in
          this browser.
        </p>

        <label
          htmlFor="token"
          className="mt-6 block font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400"
        >
          Server token
        </label>
        <input
          id="token"
          data-testid="login-token-input"
          type="password"
          autoComplete="off"
          spellCheck={false}
          value={value}
          onChange={(event) => setValue(event.target.value)}
          placeholder="paste token"
          // text-base below `sm` so iOS does not zoom on focus (see
          // TextField). This is the first field anyone touches on a phone.
          className="mt-2 w-full rounded-md border border-ink-700 bg-ink-900 px-3 py-2 font-mono text-base text-fog-100 placeholder:text-fog-400/50 focus:border-tungsten-500 focus:outline-none sm:text-sm"
        />
        <button
          data-testid="login-token-submit"
          type="submit"
          className="mt-4 w-full rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
        >
          Unlock
        </button>
      </form>
    </main>
  );
}
