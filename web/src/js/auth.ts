// Authentication module
// Handles user registration, login, logout, and session management

import { postWithToken } from "./api";
import { request } from "./request";
import { getLocale, t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsproto/messages.gen";
import { closeGuestDialogs } from "./guest";
import { inputValue } from "./dom";
import { preventDoubleSubmission, withLoading } from "./loading";
import { logout } from "./logout";
import { showError, showSuccess, showWarning } from "./notifications";
import { serverErrorText } from "./serverError";
import { sendMessage } from "./socket";
import { session, setState, state } from "./state";
import { scheduleAccessTokenRefresh, tryRefreshSession } from "./tokens";
import { clearAuthForms, showAuthForm, showLetterSent, type AuthForm } from "./ui";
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
function enter(user: { token: string; user_id: string; username: string; guest?: boolean }, journalKey: string, messageKey: string): void {
    setState({
        sessionExpired: false, authToken: user.token, playerId: user.user_id, username: user.username, guest: user.guest === true,
    });
    session.save();
    scheduleAccessTokenRefresh();
    log(t(journalKey));
    if (messageKey) showSuccess(t(messageKey));
    playInThisTab();
}

/** Lets a visitor play without an account. */
export async function playAsGuest() {
    return preventDoubleSubmission('guest', () =>
        withLoading('guestBtn', async () => {
            await pendingSignOut;
            const response = await request("/api/guest", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ use_cookie: true }),
                credentials: "include"
            });
            const data = await response.json();
            if (data.status === "ok") {
                enter(data.data, "journal.guestStarted", "");
            } else {
                showError(serverErrorText(data));
            }
        }, t("guest.loading"))
    );
}

/** Makes an account of the guest, who keeps their games and the connection. */
export async function upgradeGuest() {
    return preventDoubleSubmission('upgrade', async () => {
        if (!validateRegisterForm("upgrade").isValid) return;

        return withLoading('upgradeBtn', async () => {
            const { playerId } = state;
            const response = await postWithToken("/api/guest/register", {
                username: inputValue("upgradeUsername").trim(),
                email: inputValue("upgradeEmail").trim(),
                password: inputValue("upgradePassword")
            });
            const data = await response.json();
            if (state.playerId !== playerId) return; // the session has ended meanwhile
            if (data.status !== "ok") {
                showError(t("auth.registerFailed", { message: serverErrorText(data) }));
                // The first answer was lost, or the account was made in another tab
                if (data.code === "already_registered" && (await tryRefreshSession())) closeGuestDialogs();
                return;
            }
            setState({ authToken: data.data.token, username: data.data.username, guest: false });
            session.save();
            scheduleAccessTokenRefresh();
            closeGuestDialogs();
            clearAuthForms();
            sendMessage({ type: CLIENT_MESSAGE_TYPES.GET_USER_INFO });
            log(t("journal.registered"));
            showSuccess(t("auth.registerSuccess"));
        }, t("auth.loadingRegister"));
    });
}

/** Ends the session of a guest, who has an account already. */
export function leaveGuestForLogin(): void {
    signOut();
    chooseAuthForm("login");
    document.getElementById("loginUsername")?.focus();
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
            const response = await request("/api/register", {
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
            const response = await request("/api/login", {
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
    pendingSignOut = request("/api/logout", {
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
    clearValidationErrors();
}

/** The answer of the server, or null if the recovery does not work now: no connection, or an error of the server. */
async function askForResetLink(email: string) {
    try {
        const response = await request("/api/forgot-password", {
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
        if (!validation.isValid) return;

        return withLoading('forgotBtn', async () => {
            const data = await askForResetLink(email);
            if (data?.status === "ok") {
                showLetterSent(true); // the server does not tell whether there is such an account
                document.getElementById("forgotDoneBtn")?.focus(); // the pressed button has disappeared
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
            const response = await request("/api/reset-password", {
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
    /** An empty field that the player only leaves is no mistake yet, and an error would move the button they press. */
    const bind = (id: string, validate: () => void) => {
        const field = document.getElementById(id);
        field?.addEventListener("input", debounce(validate, 300));
        field?.addEventListener("blur", () => {
            if (inputValue(id) !== "") validate();
        });
    };
    for (const id of ["loginUsername", "regUsername", "upgradeUsername"]) {
        bind(id, () => showFieldError(id, validateUsername(inputValue(id)).message));
    }
    bind("loginPassword", () => showFieldError("loginPassword", validateLoginPassword(inputValue("loginPassword")).message));
    for (const id of ["regEmail", "forgotEmail", "upgradeEmail"]) {
        bind(id, () => showFieldError(id, validateEmail(inputValue(id)).message));
    }
    for (const id of ["regPassword", "newPassword", "upgradePassword"]) bind(id, () => validateNewPassword(id));
}

export function restoreSession(): void {
    if (session.load()) {
        log(t("journal.restoringSession"));
        setState({ sessionExpired: false });
        playInThisTab(); // gets an access token first
    }
}
