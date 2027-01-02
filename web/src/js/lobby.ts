// Lobby module
// Handles lobby management and game search

import type { Incoming } from "../gameTypes";
import { openPlayedKind } from "./history";
import { t } from "../i18n/i18n";
import type { ActiveGameMessage } from "../wsproto/messages.gen";
import { hasBot, playBot } from "./bot";
import { openGame } from "./gameChoice";
import { chosenModule, currentModule, gameChanged } from "./games";
import { expectDeal } from "./gameUi/cardMotion";
import { expectIntro } from "./gameUi/intro";
import { dismissGameResult } from "./gameUi/gameResult";
import { continueInvite, endInvite } from "./invite";
import { hideLoadingOverlay, preventDoubleSubmission, showLoadingOverlay } from "./loading";
import { logout } from "./logout";
import { showError, showInfo, showWarning } from "./notifications";
import { forgetOldRematch } from "./rematch";
import { serverErrorText, type ServerError } from "./serverError";
import { isConnected, sendMessage } from "./socket";
import { batch, emptyGameState, setGame, setState, state } from "./state";
import { startGameTimer, stopGameTimer } from "./timers";
import { signalNewGame } from "./turnSignal";
import { log } from "./utils";
import { openWatchedKind, resumeWatching, watchFailed } from "./watch";
import { connectWebSocket } from "./websocket";

export function handleNewGame(gameId: string) {
    log(t("journal.gameFound"));
    expectDeal();
    expectIntro();
    signalNewGame(state.isSearchingForGame || !!state.invite);
    batch(() => {
        endInvite();
        dismissGameResult();
        // Nothing of the previous game may stay: the cards come with the next message
        setState({
            isSearchingForGame: false,
            startingGame: false,
            rematch: null,
            botOffer: null,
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
            setState({ startingGame: false, entering: false });
            if (state.openedInvite) showWarning(t("serverError.already_in_game"));
            endInvite();
            setState({ isSearchingForGame: false });
            if (state.gameState.gameId === gameId) return;
            dismissGameResult();
            setState({ gameState: { ...emptyGameState(), gameId } }); // offers to return to it
        });
        return;
    }

    setState({ startingGame: false, entering: false });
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
        logout(true); // it tells the player to log in again
    }
    if (["invite_not_found", "invite_taken", "already_in_game"].includes(data.code ?? "")) endInvite();
    if (data.code === "game_not_found" || data.code === "game_finished") watchFailed();
    if (data.code === "search_failed" && state.isSearchingForGame) {
        // The server is not looking for an opponent, so the player must not go on waiting
        resetSearch();
    }
    setState({ startingGame: false, entering: false });
    currentModule().moveRefused();
    if (data.code !== "account_not_found") showError(text);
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

/** Closes the result of the last game and begins the next one of the same kind: with the bot at once, if it was the opponent. */
export function playAgain(): void {
    const { finished, watching, players } = state.gameState;
    openGame(finished && !watching ? currentModule().kind : state.chosenKind); // it may have begun by the link of a friend
    if (finished && hasBot(players)) {
        batch(() => {
            dismissGameResult();
            playBot();
        });
        return;
    }
    if (state.isSearchingForGame) dismissGameResult(); // back to the search, which has gone on
    else toggleSearch();
    document.getElementById("searchBtn")?.focus(); // the pressed button has disappeared
}

/** Nobody plays the game whose list is open: the player can begin. */
export function searchFromWatchList(): void {
    openWatchedKind();
    if (!state.isSearchingForGame) toggleSearch();
    document.getElementById("searchBtn")?.focus(); // the pressed button has disappeared
}

/** The same from the list of the finished games, if there are none. */
export function searchFromHistory(): void {
    openPlayedKind();
    if (!state.isSearchingForGame) toggleSearch();
    document.getElementById("searchBtn")?.focus();
}

export function stopSearch() {
    if (sendMessage({ type: "set_ready", ready: false })) log(t("journal.searchCanceled"));
    resetSearch();
}

/** Shows that there is no search. The server is not told about it. */
function resetSearch(): void {
    setState({ isSearchingForGame: false, botOffer: null });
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
