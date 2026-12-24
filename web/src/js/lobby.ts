// Lobby module
// Handles lobby management, game search, and user statistics

import { t } from "../i18n/i18n";
import { applySearchButtonState } from "../widgets";
import { state, session } from "./state";
import { log } from './utils';
import { sendMessage } from './websocket';
import { logout } from './auth';
import { startGameTimer } from './timers';
import { showError, showWarning } from './notifications';
import { preventDoubleSubmission, buttonStateManager, showLoadingOverlay, hideLoadingOverlay } from './loading';
import { setText } from "./dom";
import { syncConnectionBadge } from "./ui";

interface ActiveGameMessage {
    data?: { game_id?: string };
}

interface UserInfoMessage {
    data?: { wins?: number | string; losses?: number | string; rating?: number | string };
}

function toInt(value: number | string | undefined): number {
    return parseInt(String(value), 10);
}

export function loadUserStats() {
    if (!state.authToken) {
        log("⚠️ Could load stats without auth");
        return;
    }

    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        sendMessage({ type: "get_user_info" });
    } else {
        log("⚠️ Could not connect to verify session");
    }
}

export function getActiveGame() {
    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        sendMessage({ type: "get_active_game" });
    } else {
        log("⚠️ Not connected, cannot check for active game");
    }
}

export { patchLobbySearchStatusFromPlayers as updateLobby } from './gameUi/patchLobbySearch';

export function handleNewGame(gameId: string) {
    log(`🎮 Game found! Starting game: ${gameId}`);
    state.gameState.gameId = gameId;
    session.save();
    
    // Initialize game time
    state.gameState.gameStartTime = Date.now();
    state.gameState.elapsedTime = 0;
    state.gameState.turnElapsedTime = 0;
    state.gameState.lastTurnElapsedTime = 0;
    state.gameState.lastTurnElapsedTimeUpdate = null;
    startGameTimer();
    
    // Hide active game notice
    document.getElementById("activeGameNotice")?.classList.add("hidden");
    
    state.isSearchingForGame = false;
    // Reset search button loading state
    buttonStateManager.reset('searchBtn');
    // Hide search button since we're in an active game
    updateSearchButton({ text: "", hidden: true });
    syncConnectionBadge();
    
    // Clear search status
    setText("searchStatus", t("game.foundStarting"));
    
    setText("gameId", gameId);
    document.getElementById("gameSection")?.classList.remove("hidden");
}

export function handleActiveGame(data: ActiveGameMessage) {
    if (data.data && data.data.game_id) {
        const gameId = data.data.game_id;
        // On connect the server pushes game_state itself, so the game may already be on screen
        const alreadyShown =
            state.gameState.gameId === gameId &&
            document.getElementById("gameSection")?.classList.contains("hidden") === false;
        log("🎮 Found active game: " + gameId);

        state.gameState.gameId = gameId;
        session.save();
        state.isSearchingForGame = false;

        // Offer to rejoin unless the player is already in the game
        document.getElementById("activeGameNotice")?.classList.toggle("hidden", alreadyShown);

        // Hide search button since we have an active game
        updateSearchButton({ text: "", hidden: true });
        syncConnectionBadge();
    } else {
        // No active game
        state.gameState.gameId = null;
        session.clearGame();
        state.isSearchingForGame = false;
        const activeGameNotice = document.getElementById("activeGameNotice");
        if (activeGameNotice) {
            activeGameNotice.classList.add("hidden");
        }

        // Show search button since there's no active game
        updateSearchButton({ text: t("connection.searchGame"), variant: "default", hidden: false });
        syncConnectionBadge();
    }
}

export function handleUserInfo(data: UserInfoMessage) {
    if (data.data) {
        const wins = toInt(data.data.wins) || 0;
        const losses = toInt(data.data.losses) || 0;
        const rating = toInt(data.data.rating);
        const ratingVal = Number.isFinite(rating) ? rating : 1500;

        const winsEl = document.getElementById("userWins");
        const lossesEl = document.getElementById("userLosses");
        const ratingEl = document.getElementById("userRating");

        if (winsEl && lossesEl) {
            winsEl.textContent = `${wins}`;
            lossesEl.textContent = `${losses}`;
            if (ratingEl) {
                ratingEl.textContent = `${ratingVal}`;
            }
            log(`📊 Statistics updated: ${wins} wins, ${losses} losses, rating ${ratingVal}`);
        }
    }
}

export function handleError(data: { message?: string }) {
    log(`❌ Error: ${data.message}`);
    const errorMsg = data.message ? data.message.toLowerCase() : "";
    
    // Check if error is due to session expiration
    if (errorMsg.includes("session has expired") || 
        errorMsg.includes("expired") || 
        errorMsg.includes("please log in again")) {
        log("🔒 Session expired - logging out...");
        state.sessionExpired = true;
        logout(true);
    } 
    // Check if error is due to user not found
    else if (errorMsg.includes("user not found") || 
             errorMsg.includes("user_not_found") ||
             errorMsg.includes("player not found") ||
             errorMsg.includes("player_not_found")) {
        log("🔒 User not found - logging out...");
        state.sessionExpired = true;
        logout(true);
        showError(t("lobby.accountNotFound"));
    } 
    else {
        showError(data.message ?? "");
    }
}

export function updateSearchButton(opts: {
    text?: string;
    variant?: "default" | "cancel";
    hidden?: boolean;
}): void {
    const searchBtn = document.getElementById("searchBtn") as HTMLButtonElement | null;
    applySearchButtonState(searchBtn, opts);
}

/** Re-apply translated labels to the search button from its current visible/cancel state. */
export function syncSearchButtonI18n(): void {
    const btn = document.getElementById("searchBtn") as HTMLButtonElement | null;
    if (!btn || btn.classList.contains("hidden")) {
        return;
    }
    if (btn.classList.contains("search-btn--cancel")) {
        updateSearchButton({ text: t("connection.cancelSearch"), variant: "cancel", hidden: false });
    } else {
        updateSearchButton({ text: t("connection.searchGame"), variant: "default", hidden: false });
    }
}

export function toggleSearch() {
    if (state.isSearchingForGame) {
        stopSearch();
        return;
    }
    startConnectWebSocket().then(() => {
        log("WebSocket connection requested");
    });
    doStartSearch();
}

async function startConnectWebSocket() {
    if (!state.authToken) {
        showWarning(t("lobby.loginFirst"));
        return;
    }

    // Ensure WebSocket is connected
    if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
        log("⚠️ Not connected to server, connecting first...");
        // Import dynamically to avoid circular dependency
        const { connectWebSocket: connect } = await import('./websocket');
        await connect();
        if (state.socket && state.socket.readyState === WebSocket.CLOSED) {
            log("❌ Failed to connect to server");
        }
    }
}

function doStartSearch() {
    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        state.isSearchingForGame = true;
        updateSearchButton({ text: t("connection.cancelSearch"), variant: "cancel", hidden: false });
        const searchBtn = document.querySelector<HTMLButtonElement>("#searchBtn");
        if (searchBtn) {
            searchBtn.disabled = false;
            searchBtn.classList.remove("button-loading");
        }
        sendMessage({ type: "set_ready", ready: true });
        syncConnectionBadge();
        log("🔍 Searching for game...");
    } else {
        log("❌ Cannot start search: not connected");
        state.isSearchingForGame = false;
        buttonStateManager.reset("searchBtn");
        syncConnectionBadge();
    }
}

export function stopSearch() {
    state.isSearchingForGame = false;

    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        sendMessage({ type: "set_ready", ready: false });
        log("❌ Search canceled");
    }

    buttonStateManager.reset("searchBtn");
    updateSearchButton({ text: t("connection.searchGame"), variant: "default", hidden: false });
    const searchBtn = document.querySelector<HTMLButtonElement>("#searchBtn");
    if (searchBtn) {
        searchBtn.disabled = false;
    }
    syncConnectionBadge();

    // Clear search status
    setText("searchStatus", "");

    // Hide game section when canceling search (if no active game)
    if (!state.gameState.gameId) {
        document.getElementById("gameSection")?.classList.add("hidden");
    }
}

export async function rejoinGame() {
    // Prevent double-submission
    return preventDoubleSubmission('rejoinGame', async () => {
        if (!state.authToken) {
            showWarning(t("lobby.loginFirst"));
            return;
        }

        // Show loading overlay
        const overlayId = showLoadingOverlay("gameSection", t("game.rejoinOverlay"));

        try {
            await getActiveGame();
            if (!state.gameState.gameId) {
                showWarning(t("lobby.noActiveGame"));
                state.gameState.gameId = null;
                session.clearGame();
                return;
            }

            // Connect to WebSocket if not already connected
            if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
                doStartSearch();
            } else {
                // Already connected, show game section and request game state
                if (state.gameState.gameId) {
                    log("🔄 Rejoining game: " + state.gameState.gameId);
                    document.getElementById("gameSection")?.classList.remove("hidden");
                    setText("gameId", state.gameState.gameId);

                    sendMessage({ type: "get_game_state", game_id: state.gameState.gameId });
                }
            }
        } finally {
            // Hide loading overlay
            hideLoadingOverlay(overlayId);
        }
    });
}

// connectWebSocket is imported dynamically in startConnectWebSocket to avoid circular dependency

