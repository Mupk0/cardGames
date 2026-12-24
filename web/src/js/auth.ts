// Authentication module
// Handles user registration, login, logout, and session management

import { encodeClientMessage } from "@wsproto";
import { apiUrl } from "../env";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsConstants";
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
import { resetSliceCache } from './gameUi/sliceCache';

/** Refresh access JWT this many ms before `exp` so the server never sees an expired token on the socket. */
const ACCESS_REFRESH_LEAD_MS = 60_000;
/** If proactive refresh fails, retry once after this delay while the token is still valid. */
const ACCESS_REFRESH_RETRY_MS = 30_000;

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
    if (!state.authToken || !state.refreshToken || state.sessionExpired) {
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
    if (!state.authToken || !state.refreshToken || state.sessionExpired) {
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
        connectWebSocket();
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
        
        const regUsername = document.getElementById("regUsername").value.trim();
        const regEmail = document.getElementById("regEmail").value.trim();
        const regPassword = document.getElementById("regPassword").value;
        
        // Use loading utility to manage button state
        return withLoading('registerBtn', async () => {
            const response = await fetch(apiUrl("/api/register"), {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ username: regUsername, email: regEmail, password: regPassword })
            });

            const data = await response.json();
            if (data.status === "ok") {
                state.sessionExpired = false;
                state.authToken = data.data.token;
                state.refreshToken = data.data.refresh_token || '';
                state.playerId = data.data.user_id;
                state.username = data.data.username;
                session.save();
                scheduleAccessTokenRefresh();
                updateAuthUI(true);
                log("✅ Registration successful");
                showSuccess(t("auth.registerSuccess"));
                scheduleSocketConnect();
            } else {
                showError(t("auth.registerFailed", { message: String(data.message ?? "") }));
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
        
        const loginUsername = document.getElementById("loginUsername").value.trim();
        const loginPassword = document.getElementById("loginPassword").value;
        
        // Use loading utility to manage button state
        return withLoading('loginBtn', async () => {
            const response = await fetch(apiUrl("/api/login"), {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ username: loginUsername, password: loginPassword })
            });

            const data = await response.json();
            if (data.status === "ok") {
                state.sessionExpired = false;
                state.authToken = data.data.token;
                state.refreshToken = data.data.refresh_token || '';
                state.playerId = data.data.user_id;
                state.username = data.data.username;
                session.save();
                scheduleAccessTokenRefresh();
                updateAuthUI(true);
                log("✅ Login successful");
                showSuccess(t("auth.loginSuccess"));
                scheduleSocketConnect();
            } else {
                showError(t("auth.loginFailed", { message: String(data.message ?? "") }));
            }
        }, t("auth.loadingLogin"));
    });
}

export function logout(isExpired = false) {
    clearAccessTokenRefreshSchedule();
    state.sessionExpired = true;
    
    // Send leave_lobby message to server (only if not expired, as connection may be closed)
    if (!isExpired && state.socket && state.socket.readyState === WebSocket.OPEN) {
        state.socket.send(encodeClientMessage({ type: CLIENT_MESSAGE_TYPES.LEAVE_LOBBY }));
    } else if (isExpired) {
        log("⚠️ Session expired - skipping leave_lobby message");
    } else {
        log("⚠️ Could not connect to verify session");
    }
    
    state.authToken = '';
    state.refreshToken = '';
    state.playerId = '';
    state.username = '';
    state.gameState.gameId = null;
    state.isSearchingForGame = false;

    // Drop memoized DOM-patch hashes so the next session re-renders from scratch
    // instead of skipping based on a previous user's cached slice.
    resetSliceCache();
    
    // Close WebSocket connection on logout
    if (state.socket) {
        state.socket.close();
        state.socket = null;
    }
    session.clear();
    syncConnectionBadge();
    updateAuthUI(false);
    log("🚪 Logged out");
    
    // Show appropriate message based on logout reason
    if (isExpired) {
        showWarning(t("auth.sessionExpired"));
    }
}

export function showRegister() {
    const loginForm = document.getElementById("loginForm");
    const registerForm = document.getElementById("registerForm");
    if (loginForm) loginForm.classList.add("hidden");
    if (registerForm) registerForm.classList.remove("hidden");
    
    // Clear validation errors when switching forms
    clearValidationErrors();
}

export function showLogin() {
    const registerForm = document.getElementById("registerForm");
    const loginForm = document.getElementById("loginForm");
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
    const loginUsername = document.getElementById("loginUsername");
    const loginPassword = document.getElementById("loginPassword");
    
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
    const regUsername = document.getElementById("regUsername");
    const regEmail = document.getElementById("regEmail");
    const regPassword = document.getElementById("regPassword");
    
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

export async function restoreSession() {
    if (session.load()) {
        log("🔄 Restoring session...");
        state.sessionExpired = false;
        updateAuthUI(true);
        scheduleAccessTokenRefresh();
        scheduleSocketConnect();
    }
}

/** Exchange refresh token for new access + refresh pair. Returns true if session was renewed. */
export async function tryRefreshSession() {
    if (!state.refreshToken) {
        return false;
    }
    try {
        const response = await fetch(apiUrl("/api/refresh"), {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            credentials: "same-origin",
            body: JSON.stringify({ refresh_token: state.refreshToken })
        });
        const data = await response.json();
        if (data.status === "ok" && data.data && data.data.token) {
            state.authToken = data.data.token;
            if (data.data.refresh_token) {
                state.refreshToken = data.data.refresh_token;
            }
            session.save();
            scheduleAccessTokenRefresh();
            return true;
        }
    } catch (e) {
        log("Refresh request failed: " + e);
    }
    return false;
}

