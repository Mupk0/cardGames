// UI update functions module
// Handles UI state updates and DOM manipulation

import { t } from "../i18n/i18n";
import { setText } from "./dom";
import { state } from "./state";
import { initials } from "./timers";

export function showAuthForm(form: "login" | "register"): void {
    for (const [name, formId, tabId] of [
        ["login", "loginForm", "openLoginBtn"],
        ["register", "registerForm", "openRegisterBtn"],
    ]) {
        document.getElementById(formId)?.classList.toggle("hidden", name !== form);
        document.getElementById(tabId)?.setAttribute("aria-pressed", String(name === form));
    }
    document.querySelectorAll<HTMLElement>("[data-reveals]").forEach((button) => revealPassword(button, false));
}

/** Shows or hides what is typed in the password field that the button belongs to. */
export function revealPassword(button: HTMLElement, reveal: boolean): void {
    const field = document.getElementById(button.dataset.reveals ?? "") as HTMLInputElement | null;
    if (field) field.type = reveal ? "text" : "password";
    button.setAttribute("aria-pressed", String(reveal));
}

/** A player sees the lobby and their menu, a visitor sees the login form. */
export function updateAuthUI(isLoggedIn: boolean): void {
    const show = (id: string, visible: boolean) =>
        document.getElementById(id)?.classList.toggle("hidden", !visible);

    show("authSection", !isLoggedIn);
    show("lobbySection", isLoggedIn);
    show("connectionStatus", isLoggedIn);
    show("userInfo", isLoggedIn);
    show("turnSoundBtn", isLoggedIn);
    show("logSection", isLoggedIn);
    showAuthForm("login"); // also hides a password that was shown
    show("searchBtn", true); // hidden again if there is an active game
    if (isLoggedIn) {
        setText("currentUsername", state.username ?? "");
        setText("menuUsername", state.username ?? "");
        setText("userAvatar", initials(state.username ?? ""));
    } else {
        show("gameSection", false);
        show("activeGameNotice", false);
    }
}

export function updateConnectionStatus(connected: boolean, isSearching = false): void {
    const statusEl = document.getElementById("connectionStatus");
    if (!statusEl) return;
    if (connected) {
        if (isSearching) {
            statusEl.textContent = t("connection.statusSearching");
        } else {
            statusEl.textContent = t("connection.statusConnected");
        }
    } else {
        statusEl.textContent = t("connection.statusDisconnected");
    }
    statusEl.classList.toggle("ready", connected);
    statusEl.classList.toggle("waiting", !connected);
}

/** Updates the connection badge from current socket state and `state.isSearchingForGame`. */
export function syncConnectionBadge() {
    const connected = state.socket?.readyState === WebSocket.OPEN;
    updateConnectionStatus(connected, state.isSearchingForGame);
}

export function toggleGameInfo(): void {
    const gameInfoContainer = document.getElementById("gameInfoContainer");
    const toggleBtn = document.getElementById("toggleGameInfoBtn");

    if (gameInfoContainer && toggleBtn) {
        const isVisible = !gameInfoContainer.classList.contains("hidden");
        if (isVisible) {
            gameInfoContainer.classList.add("hidden");
        } else {
            gameInfoContainer.classList.remove("hidden");
        }
        toggleBtn.textContent = isVisible ? t("game.showInfo") : t("game.hideInfo");
        toggleBtn.setAttribute("aria-expanded", isVisible ? "false" : "true");
    }
}

/** Refresh connection badge, game info toggle, and other chrome that is not rebuilt by `renderGame`. */
export function refreshChromeI18n(): void {
    syncConnectionBadge();
    const gameInfoContainer = document.getElementById("gameInfoContainer");
    const toggleBtn = document.getElementById("toggleGameInfoBtn");
    if (gameInfoContainer && toggleBtn) {
        const isVisible = !gameInfoContainer.classList.contains("hidden");
        toggleBtn.textContent = isVisible ? t("game.hideInfo") : t("game.showInfo");
    }
}

