// Requests to the server that need the access token.

import { apiUrl } from "../env";
import { state } from "./state";

/** Returns `data` of the response. Renews an expired session once; throws on any other error. */
export async function getWithToken<T>(path: string): Promise<T> {
  const get = () => fetch(apiUrl(path), { headers: { Authorization: `Bearer ${state.authToken}` } });
  let response = await get();
  if (response.status === 401) {
    const { tryRefreshSession } = await import("./auth"); // auth.ts imports the modules that use this one
    if (await tryRefreshSession()) response = await get();
  }
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return (await response.json()).data;
}
