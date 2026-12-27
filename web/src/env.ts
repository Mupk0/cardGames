/**
 * API / WebSocket base URLs for dev (Vite proxy) vs production.
 * `.env.production` examples:
 * - `VITE_API_ORIGIN=https://api.example.com` — REST prefix `/api/...` is appended.
 * - `VITE_WS_ORIGIN=wss://api.example.com` — WebSocket path `/ws` on that host.
 */

const trimSlash = (s: string) => s.replace(/\/+$/, "");

/** HTTP(S) origin for REST, no trailing slash. Empty = next to the page (Vite proxy `/api` in dev). */
export function getApiOrigin(): string {
  const raw = import.meta.env.VITE_API_ORIGIN as string | undefined;
  return raw && raw.length > 0 ? trimSlash(raw) : "";
}

/**
 * URL for API routes. `path` must start with `/api/` (e.g. `/api/login`). Without VITE_API_ORIGIN it is relative
 * to the page, because the game can be under a path of a site, such as `/games/`.
 */
export function apiUrl(path: string): string {
  const p = path.startsWith("/") ? path : `/${path}`;
  const origin = getApiOrigin();
  return origin ? `${origin}${p}` : `.${p}`;
}

/** Address before `/ws`, e.g. `wss://game.example.com`. By default it is the directory of the page. */
export function getWebSocketBase(): string {
  const raw = import.meta.env.VITE_WS_ORIGIN as string | undefined;
  if (raw && raw.length > 0) {
    return trimSlash(raw);
  }
  return `${location.protocol === "https:" ? "wss:" : "ws:"}//${location.host}${location.pathname.replace(/\/[^/]*$/, "")}`;
}

/** Build the game WebSocket URL with a one-time ticket: access tokens must not appear in addresses. */
export function gameWebSocketUrl(ticket: string): string {
  return `${getWebSocketBase()}/ws?ticket=${encodeURIComponent(ticket)}`;
}
