// Game logic module
// Handles game state updates and game actions

import type { CardCode, ServerGameStatePayload } from "../gameTypes";
import { t } from "../i18n/i18n";
import { session, state } from "./state";
import {log} from './utils';
import {sendMessage} from './websocket';
import {parseCard} from './cards';
import {startGameTimer, stopGameTimer, updateGameTimeDisplay, updateTurnTimeDisplay} from './timers';
import {renderGame, renderOpponentsHands} from './render';
import {loadUserStats, updateSearchButton} from './lobby';
import { setText } from './dom';
import { syncConnectionBadge } from './ui';
import {showError, showInfo, showSuccess, showWarning} from './notifications';
import {ErrorCategory, withErrorHandling} from './errorHandler';
import {buttonStateManager, preventDoubleSubmission} from './loading';
import { registerHandPlayHandler } from './handPlayAction';

export type PlayTurnContext = {
    phase: string;
    attackerId: string | null;
    defenderId: string | null;
    currentPlayer: string | null;
    playerId: string;
};

/** Pure: whether it is this player's attack/defend turn (same rules as `playCard`). */
export function computePlayTurnFlags(ctx: PlayTurnContext): {
    isAttacker: boolean;
    isDefender: boolean;
    isCurrentPlayer: boolean;
    isMyAttackTurn: boolean;
    isMyDefendTurn: boolean;
} {
    const isAttacker = ctx.attackerId === ctx.playerId;
    const isDefender = ctx.defenderId === ctx.playerId;
    const isCurrentPlayer = ctx.currentPlayer === ctx.playerId;
    return {
        isAttacker,
        isDefender,
        isCurrentPlayer,
        isMyAttackTurn: ctx.phase === "attack" && isAttacker && isCurrentPlayer,
        isMyDefendTurn: ctx.phase === "defend" && isDefender && isCurrentPlayer,
    };
}

/** Pure: attack keys on the table that are not defended yet (empty / null / undefined defend slot). */
export function listUndefendedAttackCards(
    tableCards: Record<string, string | null | undefined> | null | undefined
): string[] {
    if (!tableCards) return [];
    return Object.entries(tableCards)
        .filter(([, defendCard]) => !defendCard)
        .map(([attackCard]) => attackCard);
}

/** Pure: committed + pending + one new attack card vs defender hand size. */
export function attackWouldExceedDefenderHandSize(opts: {
    tableCards: Record<string, unknown> | null | undefined;
    pendingAttacks: readonly string[] | null | undefined;
    defenderHandSize: number;
}): boolean {
    const committed = opts.tableCards ? Object.keys(opts.tableCards).length : 0;
    const pending = opts.pendingAttacks?.length ?? 0;
    const totalAttackCards = committed + pending + 1;
    return totalAttackCards > opts.defenderHandSize;
}

const updateGameStateInternal = (data: ServerGameStatePayload) => {
    // Update finished status
    if (data.finished !== undefined) {
        state.gameState.finished = data.finished;
    }
    
    // Update game ID if provided
    if (data.game_id) {
        state.gameState.gameId = data.game_id;
        if (!data.finished) {
            session.save(); // Save game ID when we receive game state (only if not finished)
        }
    }
    
    // Update all game state fields
    if (data.hand) state.gameState.hand = data.hand;
    if (data.round !== undefined) state.gameState.round = data.round;
    if (data.deck_size !== undefined) state.gameState.deckSize = data.deck_size;
    if (data.current_player !== undefined) {
        const previousCurrentPlayer = state.gameState.currentPlayer;
        state.gameState.currentPlayer = data.current_player;
        
        // If current player changed, reset turn time tracking
        // End Turn button visibility is now handled by state observers
        if (data.current_player !== previousCurrentPlayer) {
            if (data.current_player) {
                // New current player - reset turn time tracking
                state.gameState.lastTurnElapsedTime = 0;
                state.gameState.lastTurnElapsedTimeUpdate = null;
            } else {
                // No current player - clear turn time tracking
                state.gameState.turnElapsedTime = 0;
                state.gameState.lastTurnElapsedTime = 0;
                state.gameState.lastTurnElapsedTimeUpdate = null;
            }
        }
        
        // Update turn time display only if it's the logged-in user's turn
        if (data.current_player === state.playerId) {
            updateTurnTimeDisplay();
        } else {
            // Not the logged-in user's turn - hide turn time
            // End Turn button visibility is handled by state observers
            const turnTimeEl = document.getElementById("turnTime");
            const turnTimeContainer = turnTimeEl ? turnTimeEl.closest('.info-item') : null;
            if (turnTimeContainer) {
                turnTimeContainer.classList.add("hidden");
            }
        }
    }
    if (data.attacker_id) state.gameState.attackerId = data.attacker_id;
    if (data.defender_id) state.gameState.defenderId = data.defender_id;
    if (data.phase) {
        state.gameState.phase = data.phase;
        // End Turn button visibility is now handled by state observers
        // No need to manually hide it here when phase changes
    }
    if (data.trump_card) {
        state.gameState.trumpCard = data.trump_card;
        // Derive trump suit from trump card
        const parsed = parseCard(state.gameState.trumpCard);
        state.gameState.trumpSuit = parsed.suit;
    }
    if (data.last_defended_pair !== undefined) {
        if (data.last_defended_pair) {
            state.gameState.lastDefendedPair = {
                attackCard: data.last_defended_pair.attack_card,
                defendCard: data.last_defended_pair.defend_card,
            };
        } else {
            state.gameState.lastDefendedPair = null;
        }
    }
    // Handle table cards with delay for showing beaten cards
    if (data.table_cards !== undefined) {
        const previousTableCards = state.gameState.tableCards || {};
        const newTableCards = data.table_cards;

        // Table is being cleared after all cards were defended - delay the clear to show beaten cards
        // This handles the case where server sends clear immediately after all cards are defended
        // Store a snapshot of the beaten cards BEFORE clearing, including last defended pair info
        const snapshot = JSON.parse(JSON.stringify(previousTableCards));
        const pair = state.gameState.lastDefendedPair;
        const beatenCardsSnapshot = pair
            ? { ...snapshot, [pair.attackCard]: pair.defendCard }
            : { ...snapshot };
        
        // Check if all cards were just defended (transition from some undefended to all defended)
        const previousHasCards = Object.keys(previousTableCards).length > 0;
        const newHasCards = Object.keys(newTableCards).length > 0;
        
        // Check if previous cards were all defended (all have non-empty defendCard values)
        const previousAllDefended = previousHasCards &&
            Object.values(beatenCardsSnapshot).every(defendCard => defendCard !== "" && defendCard !== null && defendCard !== undefined);
        
        // Check if table is being cleared (transition from cards to empty)
        const tableBeingCleared = previousHasCards && !newHasCards;
        
        // Check if cards were picked up (cleared but not all were defended)
        const cardsPickedUp = tableBeingCleared && !previousAllDefended;
        
        console.debug(`🃏 Table cards update - previous: ${Object.keys(previousTableCards).length} cards, new: ${Object.keys(newTableCards).length} cards, previousAllDefended: ${previousAllDefended}, tableBeingCleared: ${tableBeingCleared}, cardsPickedUp: ${cardsPickedUp}, showBeatenCards: ${state.gameState.showBeatenCards}`);
        
        // If we're currently showing beaten cards, ignore ALL table_cards updates until delay expires
        if (state.gameState.showBeatenCards) {
            if (tableBeingCleared) {
                // Store that we need to clear after delay
                state.gameState.pendingTableClear = true;
                console.debug(`⏸️ Showing beaten cards - ignoring clear update, pendingTableClear set to true`);
            } else {
                console.debug(`⏸️ Showing beaten cards - ignoring table update`);
            }
            // Don't update tableCards - keep showing the beaten cards snapshot
            // Skip the rest of the table_cards handling, but continue with other updates
        } else if (cardsPickedUp) {
            // Cards were picked up (not beaten) - hide them immediately, no delay
            state.gameState.tableCards = {};
            state.gameState.pendingTableClear = false;
            state.gameState.beatenCardsSnapshot = null;
            state.gameState.lastDefendedPair = null;
            console.debug(`📥 Cards picked up - hiding immediately`);
            // Don't render here - will be rendered at the end of updateGameStateInternal
        } else if (tableBeingCleared && previousAllDefended) {
            state.gameState.beatenCardsSnapshot = beatenCardsSnapshot;

            // Store last defended pair info with the snapshot so we can highlight it
            state.gameState.showBeatenCards = true;
            state.gameState.pendingTableClear = true;
            
            console.debug(`📸 Stored beaten cards snapshot (clearing after all defended): ${JSON.stringify(snapshot)}`);
            // Don't update tableCards yet - keep showing the snapshot
            renderGame();
            
            // Delay the actual clearing
            setTimeout(() => {
                state.gameState.tableCards = {};
                state.gameState.showBeatenCards = false;
                state.gameState.beatenCardsSnapshot = null;
                state.gameState.lastDefendedPair = null;
                state.gameState.pendingTableClear = false;
                console.debug(`✅ Delay expired - clearing table`);
                renderGame();
            }, 2000); // 2-second delay to show beaten cards
        } else {
            // Normal update (not all defended, or no change in defense status)
            state.gameState.tableCards = newTableCards;
            state.gameState.beatenCardsSnapshot = null;
            state.gameState.pendingTableClear = false;
            // Don't render here - will be rendered at the end of updateGameStateInternal
        }
    }
    if (data.pending_attacks) state.gameState.pendingAttacks = data.pending_attacks;
    if (data.pending_attacks_count !== undefined) state.gameState.pendingAttacksCount = data.pending_attacks_count;
    if (data.players) state.gameState.players = data.players;
    if (data.winner !== undefined) state.gameState.winner = data.winner;
    
    // Update elapsed time and set game start time for client-side timer
    if (data.elapsed_time !== undefined) {
        state.gameState.elapsedTime = data.elapsed_time;
        // Set game start time based on elapsed time (calculate backwards from now)
        if (state.gameState.gameStartTime === null && data.elapsed_time > 0) {
            state.gameState.gameStartTime = Date.now() - (data.elapsed_time * 1000);
        } else if (state.gameState.gameStartTime === null && data.elapsed_time === 0) {
            // Game just started
            state.gameState.gameStartTime = Date.now();
        }
        updateGameTimeDisplay();
    }
    
    // Update turn elapsed time from backend (source of truth)
    if (data.turn_elapsed_time !== undefined) {
        // Store backend value as source of truth
        state.gameState.turnElapsedTime = data.turn_elapsed_time;
        state.gameState.lastTurnElapsedTime = data.turn_elapsed_time;
        state.gameState.lastTurnElapsedTimeUpdate = Date.now();
        
        // Update turn time display only if it's the logged-in user's turn
        if (data.current_player === state.playerId) {
            updateTurnTimeDisplay();
        } else {
            // Not the logged-in user's turn - hide turn time
            const turnTimeEl = document.getElementById("turnTime");
            const turnTimeContainer = turnTimeEl ? turnTimeEl.closest('.info-item') : null;
            if (turnTimeContainer) {
                turnTimeContainer.classList.add("hidden");
            }
        }
    }

    // Handle finished game
    if (data.finished) {
        // Stop the game timer
        stopGameTimer();
        
        // Update final elapsed time
        if (data.elapsed_time !== undefined) {
            state.gameState.elapsedTime = data.elapsed_time;
            updateGameTimeDisplay();
        }
        
        // Clear session and don't save game ID for finished games
        session.clearGame();
        const activeGameNotice = document.getElementById("activeGameNotice");
        if (activeGameNotice) {
            activeGameNotice.classList.add("hidden");
        }
        
        // Show game section to display final state
        const gameSection = document.getElementById("gameSection");
        if (gameSection) {
            gameSection.classList.remove("hidden");
        }
        if (state.gameState.gameId) {
            setText("gameId", state.gameState.gameId);
        }
        
        // Render final game state
        renderGame();
        
        console.debug("🏁 Game finished! Updating statistics...");
        
        // Check if it's a draw (empty winner ID)
        if (!data.winner || data.winner === "") {
            const finishMessage = t("game.finish.draw");
            log(finishMessage);
            showInfo(finishMessage, 6000); // Show longer for important messages
            // Update user statistics (no change for draws)
            setTimeout(() => {
                loadUserStats();
            }, 500);
            
            // Hide game section after showing draw message
            setTimeout(() => {
                const gameSection = document.getElementById("gameSection");
                if (gameSection) {
                    gameSection.classList.add("hidden");
                }
                
                // Show search button since game is finished
                state.isSearchingForGame = false;
                updateSearchButton({ text: t("connection.searchGame"), variant: "default", hidden: false });
                syncConnectionBadge();
                
                // Reset game state
                state.gameState.finished = false;
                state.gameState.gameId = null;
                
                log(t("game.finishedSearchAgain"));
            }, 3000); // Hide after 3 seconds
            
            return;
        }
        
        // In Durak, the "winner" field stores the loser (durak) ID
        const loserId = data.winner;
        const loser = data.players ? data.players.find(p => p.id === loserId) : null;
        const loserName = loser ? loser.username || loserId : loserId || t("unknownPlayer");
        
        // Determine finish message - check if it was a give up or normal finish
        let finishMessage;
        if (loserId === state.playerId) {
            // Current player lost
            if (data.phase === "finished" && state.gameState.phase === "finished") {
                // Check if player gave up (phase would be "finished" immediately)
                finishMessage = t("game.finish.youLostSimple");
            } else {
                finishMessage = t("game.finish.youDurak");
            }
        } else {
            // Current player won
            if (data.phase === "finished" && state.gameState.phase === "finished") {
                finishMessage = t("game.finish.wonGaveUp", { name: loserName });
            } else {
                finishMessage = t("game.finish.wonDurak", { name: loserName });
            }
        }
        
        log(finishMessage);
        
        // Show toast notification with finish message
        if (loserId === state.playerId) {
            showError(finishMessage, 6000); // Show longer for important messages
        } else {
            showSuccess(finishMessage, 6000); // Show longer for important messages
        }
        
        // Update user statistics
        setTimeout(() => {
            loadUserStats();
        }, 500);
        
        // Hide game section after showing final state for a few seconds
        setTimeout(() => {
            const gameSection = document.getElementById("gameSection");
            if (gameSection) {
                gameSection.classList.add("hidden");
            }
            log(t("game.finishedSearchAgain"));
            // Clear game state
            state.gameState.gameId = null;
            state.gameState.finished = false;
            // Reset search button and show it (game is finished)
            state.isSearchingForGame = false;
            updateSearchButton({ text: t("connection.searchGame"), variant: "default", hidden: false });
            syncConnectionBadge();
            const searchStatus = document.getElementById("searchStatus");
            if (searchStatus) {
                searchStatus.textContent = t("game.finishedSearchAgain");
            }
        }, 3000); // Hide after 3 seconds
        
        return; // Don't process further UI updates for finished games
    }
    
    // Game is not finished - normal update flow
    if (data.game_id) {
        // Ensure game section is visible when receiving game state (reconnection scenario)
        const gameSection = document.getElementById("gameSection");
        if (gameSection) {
            gameSection.classList.remove("hidden");
        }
        const gameIdEl = document.getElementById("gameId");
        if (gameIdEl) {
            gameIdEl.textContent = data.game_id;
        }
        
        // Start timer if not already running (for reconnection scenarios)
        if (!state.gameTimeInterval && !state.gameState.finished) {
            startGameTimer();
        }
        
        // Hide active game notice since we're now in the game
        const activeGameNotice = document.getElementById("activeGameNotice");
        if (activeGameNotice) {
            activeGameNotice.classList.add("hidden");
        }
        
        // Hide search button since we're in an active game
        state.isSearchingForGame = false;
        updateSearchButton({ hidden: true });
        syncConnectionBadge();
        
        if (data.current_player !== undefined) {
            console.debug(`👤 Current player: ${data.current_player === state.playerId ? "You" : (data.current_player || "None")}`);
        }
        
        console.debug(`🎮 Active game loaded: ${data.game_id}`);
    }
    
    // Always render game state
    renderGame();
    
    // Render opponents' hands
    renderOpponentsHands();
};

// Export wrapped version with error handling
export const updateGameState = withErrorHandling(
    updateGameStateInternal,
    ErrorCategory.GAME_LOGIC,
    { action: 'updateGameState' }
);

export function playCard(card: CardCode, attackCard: CardCode | null = null) {
    // Prevent double-submission
    return preventDoubleSubmission(`playCard-${card}`, () => {
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
            showError(t("game.play.notConnected"));
            return;
        }

        const { isMyAttackTurn, isMyDefendTurn } = computePlayTurnFlags({
            phase: state.gameState.phase,
            attackerId: state.gameState.attackerId,
            defenderId: state.gameState.defenderId,
            currentPlayer: state.gameState.currentPlayer,
            playerId: state.playerId,
        });
        
        if (!isMyAttackTurn && !isMyDefendTurn) {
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

        if (isMyAttackTurn) {
            // Check if adding this card would exceed defender's hand size
            // Rule: Attacker cannot play more cards than defender has
            const defender = state.gameState.players?.find(p => p.id === state.gameState.defenderId);
            if (defender) {
                const defenderHandSize = defender.hand_size !== undefined ? defender.hand_size : (defender.hand?.length || 0);
                if (
                    attackWouldExceedDefenderHandSize({
                        tableCards: state.gameState.tableCards,
                        pendingAttacks: state.gameState.pendingAttacks,
                        defenderHandSize,
                    })
                ) {
                    showWarning(t("game.play.tooManyAttacks", { n: defenderHandSize }));
                    return;
                }
            }
            
            // Attacker: select card to add to pending attacks
            sendMessage({type: "play_card", card: card});
            log(t("journal.attackSelected", { card }));
            // Optimistically add to pending attacks for immediate UI feedback
            if (!state.gameState.pendingAttacks) {
                state.gameState.pendingAttacks = [];
            }
            if (!state.gameState.pendingAttacks.includes(card)) {
                state.gameState.pendingAttacks.push(card);
                renderGame(); // Update UI immediately
            }
        } else if (isMyDefendTurn) {
            // Defender: need to specify which attack card to beat
            let targetAttackCard = attackCard;
            
            // If no attack card specified, find an undefended attack card
            if (!targetAttackCard) {
                const undefendedCards = listUndefendedAttackCards(state.gameState.tableCards);
                
                if (undefendedCards.length === 0) {
                    showWarning(t("game.play.noAttackToDefend"));
                    return;
                }
                
                // If only one undefended card, use it; otherwise let user select
                targetAttackCard = undefendedCards[0]; // For now, use first undefended card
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

export function endTurn() {
    // Prevent double-submission
    return preventDoubleSubmission('endTurn', () => {
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
            showError(t("game.play.notConnected"));
            return;
        }

        const { isMyAttackTurn } = computePlayTurnFlags({
            phase: state.gameState.phase,
            attackerId: state.gameState.attackerId,
            defenderId: state.gameState.defenderId,
            currentPlayer: state.gameState.currentPlayer,
            playerId: state.playerId,
        });

        if (!isMyAttackTurn) {
            showWarning(t("game.play.endTurnNotAttack"));
            return;
        }

        if (!state.gameState.pendingAttacks || state.gameState.pendingAttacks.length === 0) {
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

        // End Turn button visibility is now handled by state observers
        // It will automatically hide when pendingAttacks is cleared

        // Optimistically move pending attacks to table cards for immediate UI feedback
        if (state.gameState.pendingAttacks && state.gameState.pendingAttacks.length > 0) {
            if (!state.gameState.tableCards) {
                state.gameState.tableCards = {};
            }
            state.gameState.pendingAttacks.forEach(card => {
                state.gameState.tableCards[card] = ""; // Empty string means not defended yet
            });
            state.gameState.pendingAttacks = []; // Clear pending attacks
            state.gameState.phase = "defend"; // Switch to defend phase
            renderGame(); // Update UI immediately
        }
    });
}

export function pickUp() {
    // Prevent double-submission
    return preventDoubleSubmission('pickUp', () => {
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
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
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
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

registerHandPlayHandler(playCard);
