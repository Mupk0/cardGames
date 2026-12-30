// What follows from the server's news about the game, and the moves that every game has.
// How a message changes the state is in ./gameMessage; the screen follows the state by itself, see ./view.

import type { Incoming, ServerTableState } from "../gameTypes";
import { t } from "../i18n/i18n";
import type { TurnMissedMessage } from "../wsproto/messages.gen";
import { speak } from "./accessibility";
import { withShownNames } from "./bot";
import { ErrorCategory, withErrorHandling } from "./errorHandler";
import { applyGameState } from "./gameMessage";
import { currentModule, gameChanged } from "./games";
import { dismissGameResult, showGameResult } from "./gameUi/gameResult";
import { missedTurnsText } from "./gameUi/missedTurns";
import { reportNews } from "./gameUi/moveNews";
import { refreshHistory } from "./history";
import { refreshLeaderboard } from "./leaderboard";
import { buttonStateManager, preventDoubleSubmission } from "./loading";
import { showError, showWarning } from "./notifications";
import { isConnected, sendMessage } from "./socket";
import { batch, emptyGameState, setState, state } from "./state";
import { startGameTimer, stopGameTimer } from "./timers";
import { log } from "./utils";

const updateGameStateInternal = (message: ServerTableState) => {
    const data = withShownNames(message);
    // The own game takes the place of the one that has been watched
    const before = state.gameState.watching ? emptyGameState() : state.gameState;
    batch(() => {
        if (data.game_id && !data.finished) dismissGameResult(); // of the previous game
        setState({ gameState: applyGameState(before, data, Date.now()) });
        if (state.gameState.open) setState({ isSearchingForGame: false, startingGame: false, lobby: null });
        gameChanged();
    });
    reportNews(before, state.gameState, state.playerId);

    if (!data.finished) {
        if (state.gameState.open) startGameTimer();
        return;
    }
    stopGameTimer();
    showGameResult(data); // after the last move has been shown
    setTimeout(() => sendMessage({ type: "get_user_info" }), 500); // the new rating is shown in the result
    refreshHistory();
    refreshLeaderboard();
};

/** Takes the state of the player's own game, of any kind. */
export const updateGameState = withErrorHandling(
    updateGameStateInternal,
    ErrorCategory.GAME_LOGIC,
    { action: 'updateGameState' }
);

/** Long enough to be read by a player who has just looked back at the game */
const MISSED_TURN_MS = 8000;

/** Takes a turn_missed message. It follows the game_state with the number of missed turns. */
export function handleTurnMissed(message: Incoming<TurnMissedMessage>): void {
    const { missedTurns, maxMissedTurns } = state.gameState;
    const warning = missedTurnsText(missedTurns, maxMissedTurns);
    const { missedMoveText } = currentModule();
    showWarning(`${missedMoveText(message, false)} ${warning}`.trim(), MISSED_TURN_MS);
    speak(`${missedMoveText(message, true)} ${warning}`);
}

export function giveUp() {
    // Prevent double-submission
    return preventDoubleSubmission('giveUp', () => {
        if (!isConnected()) {
            showError(t("game.play.notConnected"));
            return;
        }

        if (!state.gameState.gameId) {
            showWarning(t("game.play.noActiveGame"));
            return;
        }

        if (state.gameState.finished) {
            showWarning(t("game.play.alreadyFinished"));
            return;
        }

        // Show loading state on button
        buttonStateManager.setLoading("giveUpBtn", t("game.giveUpLoading"), true);

        sendMessage({type: "give_up"});

        log(t("journal.gaveUp"));

        // Reset button after a short delay (server will update state)
        setTimeout(() => {
            buttonStateManager.reset('giveUpBtn');
        }, 1000);
    });
}
