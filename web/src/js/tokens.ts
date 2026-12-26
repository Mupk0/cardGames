// The access token: exchanging the refresh token for a new one, in time or when it is asked for.

import { apiUrl } from "../env";
import { session, setState, state } from "./state";

/** Refresh access JWT this many ms before `exp` so the server never sees an expired token on the socket. */
const ACCESS_REFRESH_LEAD_MS = 60_000;
/** If proactive refresh fails, retry once after this delay while the token is still valid. */
const ACCESS_REFRESH_RETRY_MS = 30_000;

/** Pause before a rejected refresh is repeated once, see requestRefresh. */
const REJECTED_RETRY_MS = 700;

/** Earlier versions kept the refresh token here; now it lives in an HttpOnly cookie. */
export const LEGACY_REFRESH_KEY = "refreshToken";

/** The server keeps the token of an open connection, so the connection has to be replaced. */
let onRenewedInTime: () => void = () => {};

export function setTokenRenewalHandler(handler: () => void): void {
    onRenewedInTime = handler;
}

let accessRefreshTimer: ReturnType<typeof setTimeout> | null = null;

/** Decode JWT payload `exp` (seconds → ms). No signature verification — scheduling only. */
function parseJwtExpMs(jwt: string): number | null {
    const parts = jwt.split(".");
    if (parts.length !== 3) {
        return null;
    }
    try {
        let b64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
        const pad = (4 - (b64.length % 4)) % 4;
        b64 += "=".repeat(pad);
        const json = atob(b64);
        const payload = JSON.parse(json) as { exp?: number };
        if (typeof payload.exp !== "number") {
            return null;
        }
        return payload.exp * 1000;
    } catch {
        return null;
    }
}

export function clearAccessTokenRefreshSchedule(): void {
    if (accessRefreshTimer !== null) {
        clearTimeout(accessRefreshTimer);
        accessRefreshTimer = null;
    }
}

export function scheduleAccessTokenRefresh(): void {
    clearAccessTokenRefreshSchedule();
    if (!state.authToken || state.sessionExpired) {
        return;
    }
    const expMs = parseJwtExpMs(state.authToken);
    if (!expMs) {
        return;
    }
    const delay = Math.max(0, expMs - Date.now() - ACCESS_REFRESH_LEAD_MS);
    accessRefreshTimer = setTimeout(() => {
        void runProactiveAccessRefresh();
    }, delay);
}

async function runProactiveAccessRefresh(): Promise<void> {
    accessRefreshTimer = null;
    if (!state.authToken || state.sessionExpired) {
        return;
    }
    const renewed = await tryRefreshSession();
    if (renewed) {
        onRenewedInTime();
        return;
    }
    const expMs = parseJwtExpMs(state.authToken);
    if (expMs && expMs > Date.now() + 15_000) {
        accessRefreshTimer = setTimeout(() => {
            void runProactiveAccessRefresh();
        }, ACCESS_REFRESH_RETRY_MS);
    }
}

/** "rejected" means that the user has to sign in again, "unavailable" that it makes sense to retry. */
export type RefreshResult = "renewed" | "rejected" | "unavailable";

/** Exchange the refresh token for a new pair, one tab at a time: the replaced token soon stops working. */
export async function refreshSession(): Promise<RefreshResult> {
    // Web Locks exist only on HTTPS and localhost.
    if (typeof navigator !== "undefined" && navigator.locks) {
        return navigator.locks.request("cardsgo-refresh", requestRefresh);
    }
    return requestRefresh();
}

async function requestRefresh(): Promise<RefreshResult> {
    const result = await exchangeRefreshToken();
    if (result !== "rejected" || !state.playerId) {
        return result;
    }
    // If the page was reloaded during a refresh, the token has been used, and the response with the new
    // cookie may arrive only now.
    await new Promise((resolve) => setTimeout(resolve, REJECTED_RETRY_MS));
    return state.playerId ? exchangeRefreshToken() : result;
}

async function exchangeRefreshToken(): Promise<RefreshResult> {
    const playerId = state.playerId;
    const legacy = localStorage.getItem(LEGACY_REFRESH_KEY);
    try {
        const response = await fetch(apiUrl("/api/refresh"), {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            credentials: "include",
            keepalive: true, // the new cookie must be saved even if the page is closed now
            body: JSON.stringify(legacy ? { refresh_token: legacy, use_cookie: true } : {})
        });
        if (response.status === 400 || response.status === 401) {
            localStorage.removeItem(LEGACY_REFRESH_KEY);
            return "rejected";
        }
        const data = await response.json();
        if (!response.ok || !data.data?.token) {
            return "unavailable";
        }
        localStorage.removeItem(LEGACY_REFRESH_KEY);
        if (!playerId || state.playerId !== playerId || data.data.user_id !== playerId) {
            // Logged out meanwhile, or another account signed in from another tab of this browser.
            return "rejected";
        }
        setState({ authToken: data.data.token });
        session.save();
        scheduleAccessTokenRefresh();
        return "renewed";
    } catch (e) {
        console.debug("Refresh request failed: " + e);
        return "unavailable";
    }
}

/** Returns true if the session was renewed. */
export async function tryRefreshSession(): Promise<boolean> {
    return (await refreshSession()) === "renewed";
}
