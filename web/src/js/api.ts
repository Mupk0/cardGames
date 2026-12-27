// Requests to the server that need the access token.

import { apiUrl } from "../env";
import { state } from "./state";
import { tryRefreshSession } from "./tokens";

/** Returns `data` of the response. Renews an expired session once; throws on any other error. */
export async function getWithToken<T>(path: string): Promise<T> {
  const get = () => fetch(apiUrl(path), { headers: { Authorization: `Bearer ${state.authToken}` } });
  let response = await get();
  if (response.status === 401) {
    if (await tryRefreshSession()) response = await get();
  }
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return (await response.json()).data;
}
