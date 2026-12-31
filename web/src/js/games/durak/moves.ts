// The moves of the player.

import type { CardCode } from "../../../gameTypes";
import { cardCount, t } from "../../../i18n/i18n";
import type { DurakCommand } from "../../../wsproto/messages.gen";
import { chooseTarget, focusHand } from "../../gameUi/cardKeyboard";
import { buttonStateManager, preventDoubleSubmission } from "../../loading";
import { showError, showInfo, showWarning } from "../../notifications";
import { isConnected, sendMessage } from "../../socket";
import { batch, state } from "../../state";
import { log } from "../../utils";
import { hideBeatenCards } from "./beatenCards";
import { attackContext, attackProblem, canBeat, getPlayerTurnFlags, listUncoveredAttackCards, listUndefendedAttackCards } from "./rules";
import { showMove } from "./sentMoves";

/** Sends a move of this game, and no other command. */
const send = (command: DurakCommand): boolean => sendMessage(command);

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
            send({type: "play_card", card: card});
            log(t("journal.attackSelected", { card }));
            batch(() => {
                hideBeatenCards();
                showMove({ type: "attack", card });
            });
        } else if (isMyDefendTurn) {
            // Defender: need to specify which attack card to beat
            let targetAttackCard = attackCard;
            
            if (!targetAttackCard) {
                const { durak } = state.gameState;
                const undefendedCards = listUndefendedAttackCards(durak.tableCards);
                if (undefendedCards.length === 0) {
                    showWarning(t("game.play.noAttackToDefend"));
                    return;
                }
                const beatenBy = (attackCards: CardCode[]) => attackCards.filter(c => canBeat(c, card, durak.trumpSuit));
                // Instead of a card chosen before only if there is nothing else to beat
                const uncovered = beatenBy(listUncoveredAttackCards(durak));
                const beatable = uncovered.length > 0 ? uncovered : beatenBy(undefendedCards);
                if (beatable.length === 0) {
                    showWarning(t("hand.cannotBeatAny"));
                    return;
                }
                if (beatable.length > 1) {
                    // Only a trump card can beat several: it matters which one
                    showInfo(t("hand.chooseTarget"), 3000);
                    chooseAttackCard(card, beatable);
                    return;
                }
                targetAttackCard = beatable[0];
            }
            
            // The card can still be moved or taken back: it is played at the end of the turn
            send({
                type: "select_defence",
                card: card,
                attack_card: targetAttackCard
            });
            log(t("journal.defended", { attackCard: targetAttackCard, card }));
            showMove({ type: "defend", card, attackCard: targetAttackCard });
        }
    });
}

/** The card beats several of the attack: the player chooses which one. */
function chooseAttackCard(card: CardCode, attackCards: CardCode[]): void {
    const targets = [...document.querySelectorAll<HTMLElement>("#tableCards [data-attack-card]")].filter((el) =>
        attackCards.includes(el.dataset.attackCard ?? "")
    );
    chooseTarget(card, targets, (chosen) => playCard(card, chosen.dataset.attackCard));
}

/** Takes a card selected for the attack or the defence back into the hand. */
export function unselectCard(card: CardCode): void {
    if (!send({ type: "unselect_card", card })) {
        showError(t("game.play.notConnected"));
        return;
    }
    log(t("journal.attackUnselected", { card }));
    showMove({ type: "unselect", card });
    focusHand(card);
}

export function endTurn() {
    // Prevent double-submission
    return preventDoubleSubmission('endTurn', () => {
        if (!isConnected()) {
            showError(t("game.play.notConnected"));
            return;
        }

        const { isMyAttackTurn, isMyDefendTurn } = getPlayerTurnFlags(state.gameState, state.playerId);

        if (isMyDefendTurn) {
            endDefence();
            return;
        }
        if (!isMyAttackTurn) {
            showWarning(t("game.play.endTurnNotAttack"));
            return;
        }

        const afterDefence = Object.keys(state.gameState.durak.tableCards || {}).length > 0; // then the round ends
        if (!afterDefence && !state.gameState.durak.pendingAttacks?.length) {
            showWarning(t("game.play.noPendingAttacks"));
            return;
        }

        // Show loading state on button
        buttonStateManager.setLoading("endTurnBtn", t("game.endTurnLoading"), true);

        send({type: "end_turn"});

        log(t("journal.turnEnded", { cards: cardCount(state.gameState.durak.pendingAttacks.length) }));

        // Reset button after a short delay (server will update state)
        setTimeout(() => {
            buttonStateManager.reset('endTurnBtn');
        }, 1000);

        const { pendingAttacks } = state.gameState.durak;
        if (pendingAttacks.length > 0) showMove({ type: "endTurn", cards: pendingAttacks });
    });
}

/** Beats the attack with the chosen cards. */
function endDefence(): void {
    const { durak } = state.gameState;
    const cards = Object.values(durak.pendingDefence);
    if (cards.length === 0 || listUncoveredAttackCards(durak).length > 0) {
        showWarning(t("serverError.not_all_beaten"));
        return;
    }
    send({ type: "end_turn" });
    log(t("journal.defenceEnded", { cards: cardCount(cards.length) }));
    showMove({ type: "endDefence", cards });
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
        const isDefender = state.gameState.durak.defenderId === state.playerId;
        
        if (!isDefender) {
            showWarning(t("game.play.pickUpNotDefender"));
            return;
        }

        // Check if there are cards on the board
        const hasCommittedCards = state.gameState.durak.tableCards && Object.keys(state.gameState.durak.tableCards).length > 0;
        const hasPendingAttacks = state.gameState.durak.pendingAttacks && state.gameState.durak.pendingAttacks.length > 0;
        
        if (!hasCommittedCards && !hasPendingAttacks) {
            showWarning(t("game.play.noCardsToPickUp"));
            return;
        }

        // Show loading state on button
        buttonStateManager.setLoading("pickUpBtn", t("game.pickUpLoading"), true);

        send({type: "pickup"});

        log(t("journal.pickedUp"));
        
        // Reset button after a short delay (server will update state)
        setTimeout(() => {
            buttonStateManager.reset('pickUpBtn');
        }, 1000);
    });
}
