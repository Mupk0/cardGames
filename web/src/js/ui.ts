// UI update functions module
// Handles UI state updates and DOM manipulation

import { chooseAuthPoster } from "./authPoster";
import { t } from "../i18n/i18n";
import { announce } from "./accessibility";
import { setText, setVisible } from "./dom";
import { session, state } from "./state";
import { initials } from "./timers";
import { clearValidationErrors } from "./validation";

/** "start" offers to play at once or to open one of the forms, "forgot" asks for a letter with a link, "reset" is opened by this link. */
export type AuthForm = "start" | "login" | "register" | "forgot" | "reset";

export function showAuthForm(form: AuthForm): void {
    setVisible("authTabs", form === "login" || form === "register");
    setVisible("authBackBtn", form !== "start");
    for (const [name, formId, tabId] of [
        ["start", "startPanel", ""],
        ["login", "loginForm", "openLoginBtn"],
        ["register", "registerForm", "openRegisterBtn"],
        ["forgot", "forgotForm", ""],
        ["reset", "resetForm", ""],
    ]) {
        document.getElementById(formId)?.classList.toggle("hidden", name !== form);
        document.getElementById(tabId)?.setAttribute("aria-pressed", String(name === form));
    }
    showLetterSent(false);
    chooseAuthPoster(form);
    document.querySelectorAll<HTMLElement>("[data-reveals]").forEach((button) => revealPassword(button, false));
}

/** After the letter for a new password has been sent, its text takes the place of the form. */
export function showLetterSent(sent: boolean): void {
    for (const id of ["forgotSent", "forgotDoneBtn"]) setVisible(id, sent);
    for (const id of ["forgotText", "forgotField", "forgotBtn"]) setVisible(id, !sent);
    chooseAuthPoster("forgot", sent);
}

/** Shows or hides what is typed in the password field that the button belongs to. */
export function revealPassword(button: HTMLElement, reveal: boolean): void {
    const field = document.getElementById(button.dataset.reveals ?? "") as HTMLInputElement | null;
    if (field) field.type = reveal ? "text" : "password";
    button.setAttribute("aria-pressed", String(reveal));
}

/** What a visitor sees first. */
export const firstAuthForm = (): AuthForm => (session.hadAccount() ? "login" : "start");

/** The header for a player or for a visitor. `changed` is false for the first call, when the page opens. */
export function showPlayer(playerId: string, changed: boolean): void {
    for (const id of ["userInfo", "logSection"]) setVisible(id, !!playerId);
    setVisible("localeSwitcher", !playerId);
    showAuthForm(firstAuthForm()); // also hides a password that was shown
    if (changed) clearAuthForms();
}

export function showPlayerName(name: string): void {
    setText("currentUsername", name);
    setText("menuUsername", name);
    setText("userAvatar", initials(name));
}

/** Forgets what was typed: the next person at this computer must not find the password. */
export function clearAuthForms(): void {
    for (const id of ["loginUsername", "loginPassword", "regUsername", "regEmail", "regPassword", "forgotEmail", "newPassword", "upgradeUsername", "upgradeEmail", "upgradePassword"]) {
        const field = document.getElementById(id) as HTMLInputElement | null;
        if (field) field.value = "";
    }
    clearValidationErrors();
}

let wasConnected = false;

/** The header offers to reconnect when the connection is lost, and screen readers hear about every change. */
export function syncConnection(): void {
    const { connected, isSearchingForGame, otherTab, playerId } = state;
    document.querySelector(".app-header")?.classList.toggle("app-header--offline", !connected && !otherTab && !!playerId);
    if (wasConnected !== connected && playerId) {
        const status = !connected ? "statusDisconnected" : isSearchingForGame ? "statusSearching" : "statusConnected";
        announce(t(otherTab ? "otherTab.title" : `connection.${status}`));
    }
    wasConnected = connected;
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

