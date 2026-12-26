// Authentication module
// Handles user registration, login, logout, and session management

import { apiUrl } from "../env";
import { t } from "../i18n/i18n";
import { inputValue } from "./dom";
import { preventDoubleSubmission, withLoading } from "./loading";
import { logout } from "./logout";
import { showError, showSuccess, showWarning } from "./notifications";
import { serverErrorText } from "./serverError";
import { session, setState } from "./state";
import { LEGACY_REFRESH_KEY, scheduleAccessTokenRefresh } from "./tokens";
import { showAuthForm } from "./ui";
import { log } from "./utils";
import {
    clearValidationErrors,
    debounce,
    showFieldError,
    updatePasswordStrength,
    validateLoginForm,
    validateLoginPassword,
    validatePassword,
    validateRegisterForm,
    validateUsername
} from "./validation";
import { connectWebSocket } from "./websocket";

/** The logout request in progress: a new login must wait, or the late response would drop its cookie. */
let pendingSignOut: Promise<void> = Promise.resolve();

/** Lets the player in after a successful login or registration. */
function enter(user: { token: string; user_id: string; username: string }, journalKey: string, messageKey: string): void {
    localStorage.removeItem(LEGACY_REFRESH_KEY);
    setState({ sessionExpired: false, authToken: user.token, playerId: user.user_id, username: user.username });
    session.save();
    scheduleAccessTokenRefresh();
    log(t(journalKey));
    showSuccess(t(messageKey));
    void connectWebSocket();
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
        const regPassword = inputValue("regPassword");
        
        // Use loading utility to manage button state
        return withLoading('registerBtn', async () => {
            await pendingSignOut;
            const response = await fetch(apiUrl("/api/register"), {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ username: regUsername, password: regPassword, use_cookie: true }),
                credentials: "include"
            });

            const data = await response.json();
            if (data.status === "ok") {
                enter(data.data, "journal.registered", "auth.registerSuccess");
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
                enter(data.data, "journal.loggedIn", "auth.loginSuccess");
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

/** Switches between the forms for signing in and for a new player. */
export function chooseAuthForm(form: "login" | "register"): void {
    showAuthForm(form);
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
        setState({ sessionExpired: false });
        void connectWebSocket(); // gets an access token first
    }
}
