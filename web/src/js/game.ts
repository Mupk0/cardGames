// The player's moves, and what follows from the server's news about the game.
// How a message changes the state is in ./gameMessage; the screen follows the state by itself, see ./view.

import type { CardCode, ServerGameStatePayload } from "../gameTypes";
import { t } from "../i18n/i18n";
import { canBeat } from "./cards";
import { ErrorCategory, withErrorHandling } from "./errorHandler";
import { applyGameState } from "./gameMessage";
import { hideBeatenCards, timeBeatenCards } from "./gameUi/beatenCards";
import { chooseAttackCard, focusHand } from "./gameUi/cardKeyboard";
import { dismissGameResult, showGameResult } from "./gameUi/gameResult";
import { reportNews } from "./gameUi/moveNews";
import { attackContext, attackProblem, getPlayerTurnFlags } from "./gameUi/playerTurn";
import { refreshHistory } from "./history";
import { refreshLeaderboard } from "./leaderboard";
import { buttonStateManager, preventDoubleSubmission } from "./loading";
import { showError, showInfo, showWarning } from "./notifications";
import { isConnected, sendMessage } from "./socket";
import { batch, emptyGameState, setGame, setState, state } from "./state";
import { startGameTimer, stopGameTimer } from "./timers";
import { log } from "./utils";

/** Pure: attack keys on the table that are not defended yet (empty / null / undefined defend slot). */
export function listUndefendedAttackCards(
    tableCards: Record<string, string | null | undefined> | null | undefined
): string[] {
    if (!tableCards) return [];
    return Object.entries(tableCards)
        .filter(([, defendCard]) => !defendCard)
        .map(([attackCard]) => attackCard);
}

const updateGameStateInternal = (data: ServerGameStatePayload) => {
    // The own game takes the place of the one that has been watched
    const before = state.gameState.watching ? emptyGameState() : state.gameState;
    batch(() => {
        if (data.game_id && !data.finished) dismissGameResult(); // of the previous game
        setState({ gameState: applyGameState(before, data, Date.now()) });
        if (state.gameState.open) setState({ isSearchingForGame: false, lobby: null });
        timeBeatenCards();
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

/** Takes a game_state message. */
export const updateGameState = withErrorHandling(
    updateGameStateInternal,
    ErrorCategory.GAME_LOGIC,
    { action: 'updateGameState' }
);

export function playCard(card: CardCode, attackCard: CardCode | null = null) {
    // Prevent double-submission
    return preventDoubleSubmission(`playCard-${card}`, () => {
        if (!isConnected()) {
            showError(t("game.play.notConnected"));
            return;
        }

        const { isMyAttackTurn, isMyDefendTurn, canThrowIn } = getPlayerTurnFlags(state.gameState, state.playerId);
        
        if (!isMyAttackTurn && !isMyDefendTurn && !canThrowIn) {
            showWarning(t("game.play.notYourTurn"));
            return;
        }

        if (state.gameState.finished) {
            showWarning(t("game.play.finished"));
            return;
        }

        if (!state.gameState.hand.includes(card)) {
            showError(t("game.play.noCard"));
            return;
        }

        if (isMyAttackTurn || canThrowIn) {
            const problem = attackProblem(card, attackContext(state.gameState));
            if (problem) {
                showWarning(t(problem.key, problem.params));
                return;
            }

            // Attacker: select card to add to pending attacks
            sendMessage({type: "play_card", card: card});
            log(t("journal.attackSelected", { card }));
            batch(() => {
                hideBeatenCards();
                if (canThrowIn) return; // it goes straight to the table when the server confirms it
                // Shown before the server confirms it
                const selected = state.gameState.pendingAttacks;
                if (!selected.includes(card)) setGame({ pendingAttacks: [...selected, card] });
            });
        } else if (isMyDefendTurn) {
            // Defender: need to specify which attack card to beat
            let targetAttackCard = attackCard;
            
            if (!targetAttackCard) {
                const undefendedCards = listUndefendedAttackCards(state.gameState.tableCards);
                if (undefendedCards.length === 0) {
                    showWarning(t("game.play.noAttackToDefend"));
                    return;
                }
                const beatable = undefendedCards.filter(c => canBeat(c, card, state.gameState.trumpSuit));
                if (beatable.length === 0) {
                    showWarning(t("hand.cannotBeatAny"));
                    return;
                }
                if (beatable.length > 1) {
                    // Only a trump card can beat several: it matters which one
                    showInfo(t("hand.chooseTarget"), 3000);
                    chooseAttackCard(card, beatable, (chosen) => playCard(card, chosen));
                    return;
                }
                targetAttackCard = beatable[0];
            }
            
            sendMessage({
                type: "play_card",
                card: card,
                attack_card: targetAttackCard
            });
            log(t("journal.defended", { attackCard: targetAttackCard, card }));
        }
    });
}

/** Takes a card selected for the attack back into the hand. */
export function unselectCard(card: CardCode): void {
    if (!sendMessage({ type: "unselect_card", card })) {
        showError(t("game.play.notConnected"));
        return;
    }
    log(t("journal.attackUnselected", { card }));
    setGame({ pendingAttacks: state.gameState.pendingAttacks.filter((c) => c !== card) });
    focusHand(card);
}

export function endTurn() {
    // Prevent double-submission
    return preventDoubleSubmission('endTurn', () => {
        if (!isConnected()) {
            showError(t("game.play.notConnected"));
            return;
        }

        const { isMyAttackTurn } = getPlayerTurnFlags(state.gameState, state.playerId);

        if (!isMyAttackTurn) {
            showWarning(t("game.play.endTurnNotAttack"));
            return;
        }

        const afterDefence = Object.keys(state.gameState.tableCards || {}).length > 0; // then the round ends
        if (!afterDefence && !state.gameState.pendingAttacks?.length) {
            showWarning(t("game.play.noPendingAttacks"));
            return;
        }

        // Show loading state on button
        buttonStateManager.setLoading("endTurnBtn", t("game.endTurnLoading"), true);

        sendMessage({type: "end_turn"});

        log(t("journal.turnEnded", { n: state.gameState.pendingAttacks.length }));

        // Reset button after a short delay (server will update state)
        setTimeout(() => {
            buttonStateManager.reset('endTurnBtn');
        }, 1000);

        // Shown on the table before the server confirms it
        const { pendingAttacks, tableCards } = state.gameState;
        if (pendingAttacks.length > 0) {
            setGame({
                tableCards: { ...tableCards, ...Object.fromEntries(pendingAttacks.map((card) => [card, ""])) },
                pendingAttacks: [],
                phase: "defend",
            });
        }
    });
}

export function pickUp() {
    // Prevent double-submission
    return preventDoubleSubmission('pickUp', () => {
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

        // Defender can pick up cards during defend or pickup phase
        const isDefender = state.gameState.defenderId === state.playerId;
        
        if (!isDefender) {
            showWarning(t("game.play.pickUpNotDefender"));
            return;
        }

        // Check if there are cards on the board
        const hasCommittedCards = state.gameState.tableCards && Object.keys(state.gameState.tableCards).length > 0;
        const hasPendingAttacks = state.gameState.pendingAttacks && state.gameState.pendingAttacks.length > 0;
        
        if (!hasCommittedCards && !hasPendingAttacks) {
            showWarning(t("game.play.noCardsToPickUp"));
            return;
        }

        // Show loading state on button
        buttonStateManager.setLoading("pickUpBtn", t("game.pickUpLoading"), true);

        sendMessage({type: "pickup"});

        log(t("journal.pickedUp"));
        
        // Reset button after a short delay (server will update state)
        setTimeout(() => {
            buttonStateManager.reset('pickUpBtn');
        }, 1000);
    });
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
