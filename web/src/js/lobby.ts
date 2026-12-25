// Lobby module
// Handles lobby management, game search, and user statistics

import { t } from "../i18n/i18n";
import { applySearchButtonState } from "../widgets";
import { serverErrorText, type ServerError } from "./serverError";
import { state, session } from "./state";
import { log } from './utils';
import { sendMessage } from './websocket';
import { logout } from './auth';
import { startGameTimer, stopGameTimer } from './timers';
import { showError, showInfo, showWarning } from './notifications';
import { preventDoubleSubmission, buttonStateManager, showLoadingOverlay, hideLoadingOverlay } from './loading';
import { setText } from "./dom";
import { syncConnectionBadge } from "./ui";
import { expectDeal } from "./gameUi/cardMotion";
import { hideBeatenCards } from "./gameUi/beatenCards";
import { dismissGameResult, noteRating } from "./gameUi/gameResult";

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
    if (!state.playerId) {
        console.debug("⚠️ Could load stats without auth");
        return;
    }

    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        sendMessage({ type: "get_user_info" });
    } else {
        console.debug("⚠️ Could not connect to verify session");
    }
}

export function getActiveGame() {
    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        sendMessage({ type: "get_active_game" });
    } else {
        console.debug("⚠️ Not connected, cannot check for active game");
    }
}

export { patchLobbySearchStatusFromPlayers as updateLobby } from './gameUi/patchLobbySearch';

export function handleNewGame(gameId: string) {
    log(t("journal.gameFound"));
    dismissGameResult();
    expectDeal();
    // Nothing of the previous game may stay on the table
    state.gameState.finished = false;
    state.gameState.currentPlayer = null;
    state.gameState.tableCards = {};
    hideBeatenCards();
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
        console.debug("🎮 Found active game: " + gameId);

        state.gameState.gameId = gameId;
        session.save();
        state.isSearchingForGame = false;

        // Offer to rejoin unless the player is already in the game
        document.getElementById("activeGameNotice")?.classList.toggle("hidden", alreadyShown);

        // Hide search button since we have an active game
        updateSearchButton({ text: "", hidden: true });
        syncConnectionBadge();
    } else {
        // No active game. If one is still on the screen, it ended while there was no connection.
        const gameSection = document.getElementById("gameSection");
        if (gameSection && !gameSection.classList.contains("hidden") && !state.gameState.finished) {
            gameSection.classList.add("hidden");
            stopGameTimer();
            showInfo(t("lobby.noActiveGame"), 6000);
        }
        state.gameState.gameId = null;
        session.clearGame();
        const activeGameNotice = document.getElementById("activeGameNotice");
        if (activeGameNotice) {
            activeGameNotice.classList.add("hidden");
        }

        if (state.isSearchingForGame) {
            // The server stops the search when the connection is lost, so a new one has to start it again
            if (searchSocket !== state.socket) {
                doStartSearch();
            }
            return;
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
            setText("lobbyWins", `${wins}`);
            setText("lobbyLosses", `${losses}`);
            setText("lobbyRating", `${ratingVal}`);
            noteRating(ratingVal);
            log(t("journal.stats", { wins, losses, rating: ratingVal }));
        }
    }
}

export function handleError(data: ServerError) {
    const text = serverErrorText(data);
    log(t("journal.error", { message: text }));

    if (data.code === "session_expired") {
        // The server now closes the connection with code 4001, and the client renews the session.
        return;
    }
    if (data.code === "account_not_found") {
        console.debug("🔒 User not found - logging out...");
        logout(true);
    }
    if (data.code === "search_failed" && state.isSearchingForGame) {
        // The server is not looking for an opponent, so the player must not go on waiting
        resetSearch();
    }
    showError(text);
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

/** The connection on which the server has been asked to search. */
let searchSocket: WebSocket | null = null;

export function toggleSearch() {
    if (state.isSearchingForGame) {
        stopSearch();
        return;
    }
    void startConnectWebSocket();
    if (state.playerId) {
        doStartSearch();
    }
}

async function startConnectWebSocket() {
    if (!state.playerId) {
        showWarning(t("lobby.loginFirst"));
        return;
    }

    // Ensure WebSocket is connected
    if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
        console.debug("⚠️ Not connected to server, connecting first...");
        // Import dynamically to avoid circular dependency
        const { connectWebSocket: connect } = await import('./websocket');
        await connect();
        if (state.socket && state.socket.readyState === WebSocket.CLOSED) {
            console.debug("❌ Failed to connect to server");
        }
    }
}

/** Starts the search. Without a connection it begins as soon as there is one, see handleActiveGame. */
function doStartSearch() {
    dismissGameResult();
    state.isSearchingForGame = true;
    updateSearchButton({ text: t("connection.cancelSearch"), variant: "cancel", hidden: false });
    const searchBtn = document.querySelector<HTMLButtonElement>("#searchBtn");
    if (searchBtn) {
        searchBtn.disabled = false;
        searchBtn.classList.remove("button-loading");
    }
    if (sendMessage({ type: "set_ready", ready: true })) {
        searchSocket = state.socket;
        log(t("journal.searchStarted"));
    }
    syncConnectionBadge();
}

/** Closes the result of the last game and looks for the next opponent. */
export function playAgain(): void {
    if (!state.isSearchingForGame) {
        toggleSearch();
    }
    document.getElementById("searchBtn")?.focus(); // the pressed button has disappeared
}

export function stopSearch() {
    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        sendMessage({ type: "set_ready", ready: false });
        log(t("journal.searchCanceled"));
    }
    resetSearch();
}

/** Shows that there is no search. The server is not told about it. */
function resetSearch(): void {
    state.isSearchingForGame = false;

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
        if (!state.playerId) {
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
                await startConnectWebSocket(); // the server sends the game itself
            } else {
                // Already connected, show game section and request game state
                if (state.gameState.gameId) {
                    log(t("journal.gameRejoined"));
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

