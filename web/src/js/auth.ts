// Authentication module
// Handles user registration, login, logout, and session management

import { inputValue } from "./dom";
import { encodeClientMessage } from "@wsproto";
import { apiUrl } from "../env";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsConstants";
import { serverErrorText } from "./serverError";
import { state, session } from "./state";
import { log } from './utils';
import { updateAuthUI, syncConnectionBadge } from './ui';
import { showError, showSuccess, showWarning } from './notifications';
import { 
    validateLoginForm, 
    validateRegisterForm, 
    clearValidationErrors,
    debounce,
    validateUsername,
    validateEmail,
    validateLoginPassword,
    validatePassword,
    showFieldError,
    updatePasswordStrength
} from './validation';
import { withLoading, preventDoubleSubmission } from './loading';
import { forgetPlayer } from './gameUi/gameResult';
import { closeHistory } from './history';
import { closeLeaderboard } from './leaderboard';
import { resetSliceCache } from './gameUi/sliceCache';

/** Refresh access JWT this many ms before `exp` so the server never sees an expired token on the socket. */
const ACCESS_REFRESH_LEAD_MS = 60_000;
/** If proactive refresh fails, retry once after this delay while the token is still valid. */
const ACCESS_REFRESH_RETRY_MS = 30_000;

/** Pause before a rejected refresh is repeated once, see requestRefresh. */
const REJECTED_RETRY_MS = 700;

/** Earlier versions kept the refresh token here; now it lives in an HttpOnly cookie. */
const LEGACY_REFRESH_KEY = "refreshToken";

/** The logout request in progress: a new login must wait, or the late response would drop its cookie. */
let pendingSignOut: Promise<void> = Promise.resolve();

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

function clearAccessTokenRefreshSchedule(): void {
    if (accessRefreshTimer !== null) {
        clearTimeout(accessRefreshTimer);
        accessRefreshTimer = null;
    }
}

function scheduleAccessTokenRefresh(): void {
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
        const { reconnectWebSocketAfterAccessRefresh } = await import("./websocket");
        reconnectWebSocketAfterAccessRefresh();
        return;
    }
    const expMs = parseJwtExpMs(state.authToken);
    if (expMs && expMs > Date.now() + 15_000) {
        accessRefreshTimer = setTimeout(() => {
            void runProactiveAccessRefresh();
        }, ACCESS_REFRESH_RETRY_MS);
    }
}

/** WebSocket connect after auth — dynamic import avoids auth ↔ websocket circular dependency (see lobby.ts). */
function scheduleSocketConnect(): void {
    void import('./websocket').then(({ connectWebSocket }) => {
        void connectWebSocket();
    });
}

export async function register() {
    // Prevent double submission
    return preventDoubleSubmission('register', async () => {
        // Validate form before submission
        const validation = validateRegisterForm();
        if (!validation.isValid) {
            return; // Validation errors are already shown inline
        }
        
        const regUsername = inputValue("regUsername").trim();
        const regEmail = inputValue("regEmail").trim();
        const regPassword = inputValue("regPassword");
        
        // Use loading utility to manage button state
        return withLoading('registerBtn', async () => {
            await pendingSignOut;
            const response = await fetch(apiUrl("/api/register"), {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ username: regUsername, email: regEmail, password: regPassword, use_cookie: true }),
                credentials: "include"
            });

            const data = await response.json();
            if (data.status === "ok") {
                state.sessionExpired = false;
                state.authToken = data.data.token;
                localStorage.removeItem(LEGACY_REFRESH_KEY);
                state.playerId = data.data.user_id;
                state.username = data.data.username;
                session.save();
                scheduleAccessTokenRefresh();
                updateAuthUI(true);
                log(t("journal.registered"));
                showSuccess(t("auth.registerSuccess"));
                scheduleSocketConnect();
            } else {
                showError(t("auth.registerFailed", { message: serverErrorText(data) }));
            }
        }, t("auth.loadingRegister"));
    });
}

export async function login() {
    // Prevent double submission
    return preventDoubleSubmission('login', async () => {
        // Validate form before submission
        const validation = validateLoginForm();
        if (!validation.isValid) {
            return; // Validation errors are already shown inline
        }
        
        const loginUsername = inputValue("loginUsername").trim();
        const loginPassword = inputValue("loginPassword");
        
        // Use loading utility to manage button state
        return withLoading('loginBtn', async () => {
            await pendingSignOut;
            const response = await fetch(apiUrl("/api/login"), {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ username: loginUsername, password: loginPassword, use_cookie: true }),
                credentials: "include"
            });

            const data = await response.json();
            if (data.status === "ok") {
                state.sessionExpired = false;
                state.authToken = data.data.token;
                localStorage.removeItem(LEGACY_REFRESH_KEY);
                state.playerId = data.data.user_id;
                state.username = data.data.username;
                session.save();
                scheduleAccessTokenRefresh();
                updateAuthUI(true);
                log(t("journal.loggedIn"));
                showSuccess(t("auth.loginSuccess"));
                scheduleSocketConnect();
            } else {
                showError(t("auth.loginFailed", { message: serverErrorText(data) }));
            }
        }, t("auth.loadingLogin"));
    });
}

function reportSignOutFailure(): void {
    log(t("journal.signOutFailed"));
    showWarning(t("journal.signOutFailed"));
}

/** Logout requested by the user: also ends the session on the server. */
export function signOut(): void {
    const legacy = localStorage.getItem(LEGACY_REFRESH_KEY);
    pendingSignOut = fetch(apiUrl("/api/logout"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "include",
        keepalive: true,
        body: JSON.stringify(legacy ? { refresh_token: legacy } : {})
    }).then(
        (response) => {
            if (!response.ok) reportSignOutFailure();
        },
        reportSignOutFailure
    );
    logout();
}

/** Ends the session in this tab only (see signOut for the logout button). */
export function logout(isExpired = false) {
    clearAccessTokenRefreshSchedule();
    state.sessionExpired = true;
    
    // Send leave_lobby message to server (only if not expired, as connection may be closed)
    if (!isExpired && state.socket && state.socket.readyState === WebSocket.OPEN) {
        state.socket.send(encodeClientMessage({ type: CLIENT_MESSAGE_TYPES.LEAVE_LOBBY }));
    } else if (isExpired) {
        console.debug("⚠️ Session expired - skipping leave_lobby message");
    } else {
        console.debug("⚠️ Could not connect to verify session");
    }
    
    state.authToken = '';
    state.playerId = '';
    state.username = '';
    state.gameState.gameId = null;
    state.isSearchingForGame = false;

    // Drop memoized DOM-patch hashes so the next session re-renders from scratch
    // instead of skipping based on a previous user's cached slice.
    resetSliceCache();
    forgetPlayer();
    closeHistory();
    closeLeaderboard();
    
    // Close WebSocket connection on logout
    if (state.socket) {
        state.socket.close();
        state.socket = null;
    }
    session.clear();
    syncConnectionBadge();
    updateAuthUI(false);
    log(t("journal.loggedOut"));
    
    // Show appropriate message based on logout reason
    if (isExpired) {
        showWarning(t("auth.sessionExpired"));
    }
}

export function showRegister() {
    const loginForm = document.querySelector<HTMLInputElement>("#loginForm");
    const registerForm = document.querySelector<HTMLInputElement>("#registerForm");
    if (loginForm) loginForm.classList.add("hidden");
    if (registerForm) registerForm.classList.remove("hidden");
    
    // Clear validation errors when switching forms
    clearValidationErrors();
}

export function showLogin() {
    const registerForm = document.querySelector<HTMLInputElement>("#registerForm");
    const loginForm = document.querySelector<HTMLInputElement>("#loginForm");
    if (registerForm) registerForm.classList.add("hidden");
    if (loginForm) loginForm.classList.remove("hidden");
    
    // Clear validation errors when switching forms
    clearValidationErrors();
}

/**
 * Initialize real-time validation for form inputs
 */
export function initFormValidation() {
    // Login form validation
    const loginUsername = document.querySelector<HTMLInputElement>("#loginUsername");
    const loginPassword = document.querySelector<HTMLInputElement>("#loginPassword");
    
    if (loginUsername) {
        const debouncedValidate = debounce(() => {
            const value = loginUsername.value.trim();
            const validation = validateUsername(value);
            showFieldError('loginUsername', validation.message);
        }, 300);
        
        loginUsername.addEventListener('input', debouncedValidate);
        loginUsername.addEventListener('blur', () => {
            const value = loginUsername.value.trim();
            const validation = validateUsername(value);
            showFieldError('loginUsername', validation.message);
        });
    }
    
    if (loginPassword) {
        const debouncedValidate = debounce(() => {
            const value = loginPassword.value;
            const validation = validateLoginPassword(value);
            showFieldError('loginPassword', validation.message);
        }, 300);
        
        loginPassword.addEventListener('input', debouncedValidate);
        loginPassword.addEventListener('blur', () => {
            const value = loginPassword.value;
            const validation = validateLoginPassword(value);
            showFieldError('loginPassword', validation.message);
        });
    }
    
    // Register form validation
    const regUsername = document.querySelector<HTMLInputElement>("#regUsername");
    const regEmail = document.querySelector<HTMLInputElement>("#regEmail");
    const regPassword = document.querySelector<HTMLInputElement>("#regPassword");
    
    if (regUsername) {
        const debouncedValidate = debounce(() => {
            const value = regUsername.value.trim();
            const validation = validateUsername(value);
            showFieldError('regUsername', validation.message);
        }, 300);
        
        regUsername.addEventListener('input', debouncedValidate);
        regUsername.addEventListener('blur', () => {
            const value = regUsername.value.trim();
            const validation = validateUsername(value);
            showFieldError('regUsername', validation.message);
        });
    }
    
    if (regEmail) {
        const debouncedValidate = debounce(() => {
            const value = regEmail.value.trim();
            const validation = validateEmail(value);
            showFieldError('regEmail', validation.message);
        }, 300);
        
        regEmail.addEventListener('input', debouncedValidate);
        regEmail.addEventListener('blur', () => {
            const value = regEmail.value.trim();
            const validation = validateEmail(value);
            showFieldError('regEmail', validation.message);
        });
    }
    
    if (regPassword) {
        const debouncedValidate = debounce(() => {
            const value = regPassword.value;
            const validation = validatePassword(value);
            showFieldError('regPassword', validation.message);
            updatePasswordStrength('regPassword', validation.strength);
        }, 300);
        
        regPassword.addEventListener('input', debouncedValidate);
        regPassword.addEventListener('blur', () => {
            const value = regPassword.value;
            const validation = validatePassword(value);
            showFieldError('regPassword', validation.message);
            updatePasswordStrength('regPassword', validation.strength);
        });
    }
}

export function restoreSession(): void {
    if (session.load()) {
        log(t("journal.restoringSession"));
        state.sessionExpired = false;
        updateAuthUI(true);
        scheduleSocketConnect(); // gets an access token first
    }
}

/** "rejected" means that the user has to sign in again, "unavailable" that it makes sense to retry. */
export type RefreshResult = "renewed" | "rejected" | "unavailable";

/** Exchange the refresh token for a new pair, one tab at a time: the token works only once. */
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
        state.authToken = data.data.token;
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
