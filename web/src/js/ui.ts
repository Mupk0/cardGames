// UI update functions module
// Handles UI state updates and DOM manipulation

import { t } from "../i18n/i18n";
import { state } from "./state";

export function updateAuthUI(isLoggedIn: boolean): void {
    const loginForm = document.getElementById("loginForm");
    const registerForm = document.getElementById("registerForm");
    const userInfo = document.getElementById("userInfo");
    const currentUsername = document.getElementById("currentUsername");
    const connectionSection = document.getElementById("connectionSection");
    const gameSection = document.getElementById("gameSection");
    const activeGameNotice = document.getElementById("activeGameNotice");
    const searchBtn = document.getElementById("searchBtn");
    
    if (isLoggedIn) {
        if (loginForm) loginForm.classList.add("hidden");
        if (registerForm) registerForm.classList.add("hidden");
        if (userInfo) userInfo.classList.remove("hidden");
        if (currentUsername) currentUsername.textContent = state.username;
        if (connectionSection) connectionSection.classList.remove("hidden");
        // Show search button by default (will be hidden if active game found)
        if (searchBtn) {
            searchBtn.classList.remove("hidden");
        }
    } else {
        if (loginForm) loginForm.classList.remove("hidden");
        if (registerForm) registerForm.classList.add("hidden");
        if (userInfo) userInfo.classList.add("hidden");
        if (connectionSection) connectionSection.classList.add("hidden");
        if (gameSection) gameSection.classList.add("hidden");
        // Hide active game notices
        if (activeGameNotice) activeGameNotice.classList.add("hidden");
        // Show search button (no active game after logout)
        if (searchBtn) {
            searchBtn.classList.remove("hidden");
        }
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
        statusEl.className = "status-badge ready";
    } else {
        statusEl.textContent = t("connection.statusDisconnected");
        statusEl.className = "status-badge waiting";
    }
}

/** Updates the connection badge from current socket state and `state.isSearchingForGame`. */
export function syncConnectionBadge() {
    const connected = state.socket && state.socket.readyState === WebSocket.OPEN;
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

