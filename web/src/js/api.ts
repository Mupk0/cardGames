// Requests to the server that need the access token.

import { request } from "./request";
import { state } from "./state";
import { tryRefreshSession } from "./tokens";

/** Renews an expired session once. */
async function requestWithToken(path: string, init: RequestInit = {}): Promise<Response> {
  const send = () => request(path, { ...init, headers: { ...init.headers, Authorization: `Bearer ${state.authToken}` } });
  const response = await send();
  return response.status === 401 && (await tryRefreshSession()) ? send() : response;
}

/** The answer of the server, whatever it is. */
export async function postWithToken(path: string, body: object): Promise<Response> {
  return requestWithToken(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
}

/** Returns `data` of the response. Throws on any error but an expired session, which is renewed. */
export async function getWithToken<T>(path: string): Promise<T> {
  const response = await requestWithToken(path);
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return (await response.json()).data;
}
