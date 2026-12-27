// Lobby module
// Handles lobby management, game search, and user statistics

import type { Incoming } from "../gameTypes";
import { t } from "../i18n/i18n";
import type { ActiveGameMessage, UserInfoMessage } from "../wsproto/messages.gen";
import { chooseGame } from "./gameChoice";
import { chosenModule, currentModule, gameChanged } from "./games";
import { expectDeal } from "./gameUi/cardMotion";
import { dismissGameResult, noteRating } from "./gameUi/gameResult";
import { continueInvite, endInvite } from "./invite";
import { hideLoadingOverlay, preventDoubleSubmission, showLoadingOverlay } from "./loading";
import { logout } from "./logout";
import { showError, showInfo, showWarning } from "./notifications";
import { forgetOldRematch } from "./rematch";
import { serverErrorText, type ServerError } from "./serverError";
import { isConnected, sendMessage } from "./socket";
import { batch, emptyGameState, setGame, setState, state } from "./state";
import { startGameTimer, stopGameTimer } from "./timers";
import { log } from "./utils";
import { resumeWatching, watchFailed } from "./watch";
import { connectWebSocket } from "./websocket";

function toInt(value: number | string | undefined): number {
    return parseInt(String(value), 10);
}

export function handleNewGame(gameId: string) {
    log(t("journal.gameFound"));
    expectDeal();
    batch(() => {
        endInvite();
        dismissGameResult();
        // Nothing of the previous game may stay: the cards come with the next message
        setState({
            isSearchingForGame: false,
            rematch: null,
            botOffer: null,
            lobby: null,
            gameState: { ...emptyGameState(), open: true, gameId, gameStartTime: Date.now() },
        });
        gameChanged();
    });
    startGameTimer();
}

/** The answer to get_active_game. The server also sends the game itself, so it may already be on the screen. */
export function handleActiveGame(data: Incoming<ActiveGameMessage>) {
    const gameId = data.data?.game_id;
    if (gameId) {
        console.debug("🎮 Found active game: " + gameId);
        batch(() => {
            if (state.openedInvite) showWarning(t("serverError.already_in_game"));
            endInvite();
            setState({ isSearchingForGame: false });
            if (state.gameState.gameId === gameId) return;
            dismissGameResult();
            setState({ gameState: { ...emptyGameState(), gameId } }); // offers to return to it
        });
        return;
    }

    const { open, finished } = state.gameState;
    if (!finished && !resumeWatching()) {
        // If a game is still on the screen, it ended while there was no connection
        if (open) {
            stopGameTimer();
            showInfo(t("lobby.noActiveGame"), 6000);
        }
        batch(() => {
            setState({ gameState: emptyGameState() });
            gameChanged();
        });
    }
    // The server stops the search when the connection is lost, so a new one has to start it again
    if (state.isSearchingForGame && searchSocket !== state.socket) doStartSearch();
    forgetOldRematch();
    continueInvite();
}

export function handleUserInfo(data: Incoming<UserInfoMessage>) {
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
            noteRating(ratingVal);
            log(t("journal.stats", { wins, losses, rating: ratingVal }));
        }
    }
}

export function handleError(data: ServerError) {
    const text = serverErrorText(data);
    log(t("journal.error", { message: text }));

    if (data.code === "rematch_unavailable") {
        setState({ rematch: "closed" }); // shown in the result of the game
        return;
    }
    if (data.code === "session_expired") {
        // The server now closes the connection with code 4001, and the client renews the session.
        return;
    }
    if (data.code === "account_not_found") {
        console.debug("🔒 User not found - logging out...");
        logout(true);
    }
    if (["invite_not_found", "invite_taken", "already_in_game"].includes(data.code ?? "")) endInvite();
    if (data.code === "game_not_found" || data.code === "game_finished") watchFailed();
    if (data.code === "search_failed" && state.isSearchingForGame) {
        // The server is not looking for an opponent, so the player must not go on waiting
        resetSearch();
    }
    currentModule().moveRefused();
    showError(text);
}

/** The connection on which the server has been asked to search. */
let searchSocket: WebSocket | null = null;

export function toggleSearch() {
    if (state.isSearchingForGame) {
        stopSearch();
        return;
    }
    if (!state.playerId) {
        showWarning(t("lobby.loginFirst"));
        return;
    }
    if (!isConnected()) void connectWebSocket();
    doStartSearch();
}

/** Starts the search. Without a connection it begins as soon as there is one, see handleActiveGame. */
function doStartSearch() {
    dismissGameResult();
    // An offer ends with its connection, but a refusal is for the whole search
    const botOffer = state.botOffer === "declined" ? "declined" : null;
    setState({ isSearchingForGame: true, rematch: null, botOffer });
    if (sendMessage({ type: "set_ready", ready: true, kind: chosenModule().kind })) {
        searchSocket = state.socket;
        log(t("journal.searchStarted"));
    }
}

/** Closes the result of the last game and looks for the next opponent in the same kind of game. */
export function playAgain(): void {
    const { finished, watching } = state.gameState;
    if (finished && !watching) chooseGame(currentModule().kind); // it may have begun by the link of a friend
    if (!state.isSearchingForGame) {
        toggleSearch();
    }
    document.getElementById("searchBtn")?.focus(); // the pressed button has disappeared
}

export function stopSearch() {
    if (sendMessage({ type: "set_ready", ready: false })) log(t("journal.searchCanceled"));
    resetSearch();
}

/** Shows that there is no search. The server is not told about it. */
function resetSearch(): void {
    setState({ isSearchingForGame: false, lobby: null, botOffer: null });
}

export async function rejoinGame() {
    // Prevent double-submission
    return preventDoubleSubmission('rejoinGame', async () => {
        const { gameId } = state.gameState;
        if (!gameId) {
            showWarning(t("lobby.noActiveGame"));
            return;
        }
        if (isConnected()) {
            log(t("journal.gameRejoined"));
            setGame({ open: true });
            sendMessage({ type: "get_game_state", game_id: gameId });
            return;
        }
        const overlayId = showLoadingOverlay("lobbySection", t("game.rejoinOverlay"));
        try {
            await connectWebSocket(); // the server sends the game itself
        } finally {
            hideLoadingOverlay(overlayId);
        }
    });
}
