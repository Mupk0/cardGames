// Authentication module
// Handles user registration, login, logout, and session management

import { apiUrl } from "../env";
import { getLocale, t } from "../i18n/i18n";
import { inputValue, setVisible } from "./dom";
import { preventDoubleSubmission, withLoading } from "./loading";
import { logout } from "./logout";
import { showError, showSuccess, showWarning } from "./notifications";
import { serverErrorText } from "./serverError";
import { session, setState } from "./state";
import { scheduleAccessTokenRefresh } from "./tokens";
import { clearAuthForms, showAuthForm, type AuthForm } from "./ui";
import { log } from "./utils";
import {
    clearValidationErrors,
    debounce,
    showFieldError,
    validateEmail,
    validateLoginForm,
    validateLoginPassword,
    validateNewPassword,
    validateRegisterForm,
    validateUsername
} from "./validation";
import { playInThisTab } from "./websocket";

/** The logout request in progress: a new login must wait, or the late response would drop its cookie. */
let pendingSignOut: Promise<void> = Promise.resolve();

/** Lets the player in after a successful login or registration. */
function enter(user: { token: string; user_id: string; username: string; test_environment?: boolean }, journalKey: string, messageKey: string): void {
    setState({ sessionExpired: false, authToken: user.token, playerId: user.user_id, username: user.username, testEnvironment: !!user.test_environment });
    session.save();
    scheduleAccessTokenRefresh();
    log(t(journalKey));
    showSuccess(t(messageKey));
    playInThisTab();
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
    pendingSignOut = fetch(apiUrl("/api/logout"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "include",
        keepalive: true,
        body: "{}"
    }).then(
        (response) => {
            if (!response.ok) reportSignOutFailure();
        },
        reportSignOutFailure
    );
    logout();
    session.clear(); // even if another tab plays: its session ends too
}

/** Switches between the forms of a visitor. */
export function chooseAuthForm(form: AuthForm): void {
    if (form !== "reset") forgetResetLink();
    showAuthForm(form);
    setVisible("forgotSent", false);
    clearValidationErrors();
}

/** The answer of the server, or null if the recovery does not work now: no connection, or an error of the server. */
async function askForResetLink(email: string) {
    try {
        const response = await fetch(apiUrl("/api/forgot-password"), {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ email, locale: getLocale() })
        });
        return response.status < 500 ? await response.json() : null;
    } catch {
        return null;
    }
}

/** Asks for a letter with a link for a new password. */
export async function requestPasswordReset() {
    return preventDoubleSubmission('forgot', async () => {
        const email = inputValue("forgotEmail").trim();
        const validation = validateEmail(email);
        showFieldError('forgotEmail', validation.message);
        setVisible("forgotSent", false);
        if (!validation.isValid) return;

        return withLoading('forgotBtn', async () => {
            const data = await askForResetLink(email);
            if (data?.status === "ok") {
                setVisible("forgotSent", true); // the server does not tell whether there is such an account
            } else if (data?.code) {
                showError(t("auth.forgotFailed", { message: serverErrorText(data) }));
            } else {
                showError(t("auth.forgotUnavailable"));
            }
        }, t("auth.loadingForgot"));
    });
}

/** The link in a letter, see internal/auth/password_reset.go. */
const RESET_LINK = /^#reset=([\w-]{1,128})$/;

let resetSecret = "";

/** Notes the secret in the address of the page. It stays there until it is used, so a reload is harmless. */
export function readResetLink(): boolean {
    resetSecret = RESET_LINK.exec(location.hash)?.[1] ?? "";
    return !!resetSecret;
}

function forgetResetLink(): void {
    resetSecret = "";
    if (RESET_LINK.test(location.hash)) history.replaceState(null, "", location.pathname + location.search);
}

/** Saves the new password and offers to sign in with it. */
export async function resetPassword() {
    return preventDoubleSubmission('reset', async () => {
        if (!validateNewPassword("newPassword").isValid) return;

        return withLoading('resetBtn', async () => {
            const response = await fetch(apiUrl("/api/reset-password"), {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ token: resetSecret, password: inputValue("newPassword") })
            });
            const data = await response.json();
            if (data.status === "ok") {
                clearAuthForms();
                chooseAuthForm("login");
                const username = document.querySelector<HTMLInputElement>("#loginUsername");
                if (username) username.value = data.data.username;
                document.getElementById("loginPassword")?.focus();
                showSuccess(t("auth.resetSuccess"), 6000);
                return;
            }
            showError(t("auth.resetFailed", { message: serverErrorText(data) }));
            if (data.code === "reset_link_invalid") chooseAuthForm("forgot");
        }, t("auth.loadingReset"));
    });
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
    
    for (const id of ["regEmail", "forgotEmail"]) {
        const validate = () => showFieldError(id, validateEmail(inputValue(id)).message);
        document.getElementById(id)?.addEventListener('input', debounce(validate, 300));
        document.getElementById(id)?.addEventListener('blur', validate);
    }

    for (const id of ["regPassword", "newPassword"]) {
        const validate = () => validateNewPassword(id);
        document.getElementById(id)?.addEventListener('input', debounce(validate, 300));
        document.getElementById(id)?.addEventListener('blur', validate);
    }
}

export function restoreSession(): void {
    if (session.load()) {
        log(t("journal.restoringSession"));
        setState({ sessionExpired: false });
        playInThisTab(); // gets an access token first
    }
}
