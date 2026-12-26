// The moves of the player.

import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { chooseTarget, focusHand } from "../../gameUi/cardKeyboard";
import { buttonStateManager, preventDoubleSubmission } from "../../loading";
import { showError, showInfo, showWarning } from "../../notifications";
import { isConnected, sendMessage } from "../../socket";
import { batch, state } from "../../state";
import { log } from "../../utils";
import { hideBeatenCards } from "./beatenCards";
import { attackContext, attackProblem, canBeat, getPlayerTurnFlags, listUndefendedAttackCards } from "./rules";
import { setDurak } from "./setDurak";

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
                const selected = state.gameState.durak.pendingAttacks;
                if (!selected.includes(card)) setDurak({ pendingAttacks: [...selected, card] });
            });
        } else if (isMyDefendTurn) {
            // Defender: need to specify which attack card to beat
            let targetAttackCard = attackCard;
            
            if (!targetAttackCard) {
                const undefendedCards = listUndefendedAttackCards(state.gameState.durak.tableCards);
                if (undefendedCards.length === 0) {
                    showWarning(t("game.play.noAttackToDefend"));
                    return;
                }
                const beatable = undefendedCards.filter(c => canBeat(c, card, state.gameState.durak.trumpSuit));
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
            
            sendMessage({
                type: "play_card",
                card: card,
                attack_card: targetAttackCard
            });
            log(t("journal.defended", { attackCard: targetAttackCard, card }));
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

/** Takes a card selected for the attack back into the hand. */
export function unselectCard(card: CardCode): void {
    if (!sendMessage({ type: "unselect_card", card })) {
        showError(t("game.play.notConnected"));
        return;
    }
    log(t("journal.attackUnselected", { card }));
    setDurak({ pendingAttacks: state.gameState.durak.pendingAttacks.filter((c) => c !== card) });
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

        const afterDefence = Object.keys(state.gameState.durak.tableCards || {}).length > 0; // then the round ends
        if (!afterDefence && !state.gameState.durak.pendingAttacks?.length) {
            showWarning(t("game.play.noPendingAttacks"));
            return;
        }

        // Show loading state on button
        buttonStateManager.setLoading("endTurnBtn", t("game.endTurnLoading"), true);

        sendMessage({type: "end_turn"});

        log(t("journal.turnEnded", { n: state.gameState.durak.pendingAttacks.length }));

        // Reset button after a short delay (server will update state)
        setTimeout(() => {
            buttonStateManager.reset('endTurnBtn');
        }, 1000);

        // Shown on the table before the server confirms it
        const { pendingAttacks, tableCards } = state.gameState.durak;
        if (pendingAttacks.length > 0) {
            setDurak({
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

        sendMessage({type: "pickup"});

        log(t("journal.pickedUp"));
        
        // Reset button after a short delay (server will update state)
        setTimeout(() => {
            buttonStateManager.reset('pickUpBtn');
        }, 1000);
    });
}

/** Show the defending card on the table before the server confirms the move. */
export function showDefence(attackCard: CardCode, card: CardCode) {
    const { hand, durak: { tableCards } } = state.gameState;
    // If the card has left the hand, the server has already answered: its state is newer than ours
    if (!hand.includes(card) || tableCards[attackCard] !== "") {
        return;
    }
    setDurak({ tableCards: { ...tableCards, [attackCard]: card } }, { hand: hand.filter((c) => c !== card) });
}
