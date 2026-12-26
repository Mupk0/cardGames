// UI State Observers
// Sets up automatic UI updates based on state changes

import { t } from '../i18n/i18n';
import { buttonStateManager } from './loading';
import { state, stateManager } from './state';
import { ObserverManager } from './stateObservers';
import { setDialogOpen } from './dom';
import { closeGiveUpDialog } from './gameUi/giveUpDialog';
import { closeHistory } from './history';
import { closeLeaderboard } from './leaderboard';
import { showSearching } from './lobbyView';
import { updateTurnSignal } from './turnSignal';
import {updateAuthUI, syncConnectionBadge} from './ui';

// Global observer manager for UI updates
const uiObservers = new ObserverManager();

/**
 * Initialize all UI state observers
 */
export function initUIStateObservers() {
    // Observe connection status
    uiObservers.observe('socket', () => {
        syncConnectionBadge();
    }, true);
    
    // Observe authentication state
    uiObservers.observe('playerId', (playerId) => {
        const isLoggedIn = !!playerId;
        updateAuthUI(isLoggedIn);
    }, true);
    
    // The title and the sound follow whose turn it is
    for (const path of ['playerId', 'gameState.gameId', 'gameState.finished', 'gameState.currentPlayer']) {
        uiObservers.observe(path, updateTurnSignal, true);
    }

    let lastGameId: unknown = null;
    // The question whether to give up makes no sense once the game is over
    uiObservers.observe('gameState.gameId', (gameId) => {
        if (!gameId) {
            closeGiveUpDialog();
            setDialogOpen('rulesDialog', false);
        }
        // The lists must not cover a new game: its time is running. Every message about a game sets the id again.
        if (gameId && gameId !== lastGameId) {
            closeHistory();
            closeLeaderboard();
            setDialogOpen('rulesDialog', false);
        }
        lastGameId = gameId;
    });

    uiObservers.observe('isSearchingForGame', (searching) => showSearching(!!searching), true);

    // Observe End Turn button visibility
    // This requires observing multiple state paths
    const endTurnBtn = document.getElementById("endTurnBtn");
    if (endTurnBtn) {
        const updateEndTurnVisibility = () => {
            try {
                const playerId = stateManager.get('playerId');
                const gameState = state.gameState;
                
                // Safety check - ensure gameState exists
                if (!gameState) {
                    endTurnBtn.classList.add('hidden');
                    return;
                }
                
                const attackerId = gameState.attackerId;
                const currentPlayer = gameState.currentPlayer;
                const phase = gameState.phase;
                const pendingAttacks = gameState.pendingAttacks || [];
                const finished = gameState.finished || false;
                
                const isAttacker = attackerId === playerId;
                const isCurrentPlayer = currentPlayer === playerId;
                const isAttackPhase = phase === "attack";
                const hasPendingAttacks = pendingAttacks.length > 0;
                // All cards are beaten: the attacker throws in more or ends the round
                const afterDefence = Object.keys(gameState.tableCards || {}).length > 0;
                
                // Show End Turn button only if:
                // - It's the attacker's turn
                // - It's the current player's turn
                // - Phase is "attack"
                // - There are pending attacks, or beaten cards
                // - Game is not finished
                if (isAttacker && isCurrentPlayer && isAttackPhase && (hasPendingAttacks || afterDefence) && !finished) {
                    const label = hasPendingAttacks ? "game.endTurnBtn" : "game.beatenBtn";
                    if (endTurnBtn.dataset.i18n !== label) {
                        buttonStateManager.reset("endTurnBtn"); // or it would bring the old label back
                        endTurnBtn.dataset.i18n = label;
                        endTurnBtn.textContent = t(label);
                    }
                    endTurnBtn.classList.remove('hidden');
                } else {
                    endTurnBtn.classList.add('hidden');
                }
            } catch (error) {
                console.error('Error updating End Turn button visibility:', error);
                endTurnBtn.classList.add('hidden');
            }
        };
        
        // Observe all relevant paths
        uiObservers.observe('gameState.currentPlayer', updateEndTurnVisibility, true);
        uiObservers.observe('gameState.attackerId', updateEndTurnVisibility, true);
        uiObservers.observe('gameState.phase', updateEndTurnVisibility, true);
        uiObservers.observe('gameState.pendingAttacks', updateEndTurnVisibility, true);
        uiObservers.observe('gameState.tableCards', updateEndTurnVisibility, true);
        uiObservers.observe('gameState.finished', updateEndTurnVisibility, true);
    }
    
    // Observe game finished state
    uiObservers.observe('gameState.finished', (finished) => {
        const giveUpBtn = document.querySelector<HTMLButtonElement>("#giveUpBtn");
        if (giveUpBtn) {
            giveUpBtn.disabled = !!finished;
        }
    }, true);
    
    // Observe defender state for Pickup button
    // This requires observing multiple state paths, so we use a custom observer
    const pickUpBtn = document.getElementById("pickUpBtn");
    if (pickUpBtn) {
        const updatePickUpVisibility = () => {
            try {
                const playerId = stateManager.get('playerId');
                const gameState = state.gameState;
                
                // Safety check - ensure gameState exists
                if (!gameState) {
                    pickUpBtn.classList.add('hidden');
                    return;
                }
                
                const defenderId = gameState.defenderId;
                const tableCards = gameState.tableCards || {};
                const finished = gameState.finished || false;
                
                const isDefender = defenderId === playerId;
                const hasCommittedCards = Object.keys(tableCards).length > 0;
                
                if (isDefender && hasCommittedCards && gameState.phase !== "attack" && !finished) {
                    pickUpBtn.classList.remove('hidden');
                } else {
                    pickUpBtn.classList.add('hidden');
                }
            } catch (error) {
                console.error('Error updating pick up button visibility:', error);
                pickUpBtn.classList.add('hidden');
            }
        };
        
        // Observe all relevant paths
        uiObservers.observe('gameState.defenderId', updatePickUpVisibility, true);
        uiObservers.observe('gameState.tableCards', updatePickUpVisibility, true);
        uiObservers.observe('gameState.phase', updatePickUpVisibility, true);
        uiObservers.observe('gameState.finished', updatePickUpVisibility, true);
    }
}

/**
 * Cleanup all UI observers
 */
export function cleanupUIStateObservers() {
    uiObservers.cleanup();
}

