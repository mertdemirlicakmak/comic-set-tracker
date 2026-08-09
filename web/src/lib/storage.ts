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
