// UI update functions module
// Handles UI state updates and DOM manipulation

import { t } from "../i18n/i18n";
import { announce } from "./accessibility";
import { setText, setVisible } from "./dom";
import { state } from "./state";
import { initials } from "./timers";
import { clearValidationErrors } from "./validation";

/** "forgot" asks for a letter with a link, "reset" is opened by this link. */
export type AuthForm = "login" | "register" | "forgot" | "reset";

export function showAuthForm(form: AuthForm): void {
    for (const [name, formId, tabId] of [
        ["login", "loginForm", "openLoginBtn"],
        ["register", "registerForm", "openRegisterBtn"],
        ["forgot", "forgotForm", ""],
        ["reset", "resetForm", ""],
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

/** The header for a player or for a visitor. `changed` is false for the first call, when the page opens. */
export function showPlayer(playerId: string, username: string, changed: boolean): void {
    for (const id of ["userInfo", "logSection"]) setVisible(id, !!playerId);
    setVisible("localeSwitcher", !playerId);
    showAuthForm("login"); // also hides a password that was shown
    if (changed) clearAuthForms();
    setText("currentUsername", username);
    setText("menuUsername", username);
    setText("userAvatar", initials(username));
}

/** Forgets what was typed: the next person at this computer must not find the password. */
export function clearAuthForms(): void {
    for (const id of ["loginUsername", "loginPassword", "regUsername", "regEmail", "regPassword", "forgotEmail", "newPassword"]) {
        const field = document.getElementById(id) as HTMLInputElement | null;
        if (field) field.value = "";
    }
    clearValidationErrors();
}

let wasConnected = false;

/** The dot in the player's menu. The header offers to reconnect when the connection is lost. */
export function syncConnectionBadge(): void {
    const statusEl = document.getElementById("connectionStatus");
    if (!statusEl) return;
    const { connected, isSearchingForGame, otherTab } = state;
    const text = !connected
        ? t("connection.statusDisconnected")
        : t(isSearchingForGame ? "connection.statusSearching" : "connection.statusConnected");
    setText("connectionStatus", text);
    statusEl.title = text;
    statusEl.classList.toggle("hidden", !state.testEnvironment);
    statusEl.classList.toggle("ready", connected);
    statusEl.classList.toggle("searching", connected && isSearchingForGame);
    document.querySelector(".app-header")?.classList.toggle("app-header--offline", !connected && !otherTab && !!state.playerId);
    if (wasConnected !== connected && state.playerId) announce(otherTab ? t("otherTab.title") : text); // the menu is usually closed
    wasConnected = connected;
    statusEl.classList.toggle("waiting", !connected);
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

/** Like a menu, the information lies over the table: a click elsewhere or Escape closes it. */
export function initGameInfo(): void {
    const info = document.getElementById("gameInfoContainer");
    const menu = document.getElementById("gameMenu"); // has the button that hides it
    const close = () => {
        if (info && !info.classList.contains("hidden")) toggleGameInfo();
    };
    document.addEventListener("pointerdown", (e) => {
        const target = e.target as Node;
        if (!info?.contains(target) && !menu?.contains(target)) close();
    });
    document.addEventListener("keydown", (e) => {
        if (e.key === "Escape") close();
    });
}

/** The label depends on what is shown, so the language change alone does not translate it. */
export function refreshGameInfoI18n(): void {
    const gameInfoContainer = document.getElementById("gameInfoContainer");
    const toggleBtn = document.getElementById("toggleGameInfoBtn");
    if (gameInfoContainer && toggleBtn) {
        const isVisible = !gameInfoContainer.classList.contains("hidden");
        toggleBtn.textContent = isVisible ? t("game.hideInfo") : t("game.showInfo");
    }
}

