// The bearer token lives in localStorage (spec §8.3): first visit prompts
// for it, and the transport interceptor attaches it to every call.

const TOKEN_KEY = "setlist.token";

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function setToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token);
}

export function clearToken(): void {
  localStorage.removeItem(TOKEN_KEY);
}

// The log flow's setlist fallback (spec §7.2): when tonight's show has no
// setlist attached, prefill the one last logged. Written at submit time —
// the moment the choice was made — not on server ack, which may be minutes
// away behind the retry queue.
const LAST_LOGGED_SETLIST_KEY = "setlist.lastLoggedSetlist";

export function getLastLoggedSetlistId(): string | null {
  return localStorage.getItem(LAST_LOGGED_SETLIST_KEY);
}

export function setLastLoggedSetlistId(setlistId: string): void {
  localStorage.setItem(LAST_LOGGED_SETLIST_KEY, setlistId);
}
