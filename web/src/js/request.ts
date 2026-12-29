// Requests to our server over HTTP.

import { apiUrl } from "../env";

/** Longer than the server takes even under load. Without a limit a dead network would hold a request for minutes. */
export const REQUEST_TIMEOUT_MS = 15_000;

/** `fetch` that fails with a TimeoutError if the whole answer has not come in time. */
export function request(path: string, init: RequestInit = {}): Promise<Response> {
  // Old browsers have no AbortSignal.timeout
  return fetch(apiUrl(path), { ...init, signal: AbortSignal.timeout?.(REQUEST_TIMEOUT_MS) });
}
