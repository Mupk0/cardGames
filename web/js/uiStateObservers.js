// UI State Observers
// Sets up automatic UI updates based on state changes

import { stateManager } from './state.js';
import { observeState, observeVisibility, observeClass, ObserverManager } from './stateObservers.js';
import {updateAuthUI, updateConnectionStatus} from './ui.js';

// Global observer manager for UI updates
const uiObservers = new ObserverManager();

/**
 * Initialize all UI state observers
 */
export function initUIStateObservers() {
    // Observe connection status
    uiObservers.observe('socket', (socket) => {
        const isConnected = socket && socket.readyState === WebSocket.OPEN;
        updateConnectionStatus(isConnected);
    }, true);
    
    // Observe authentication state
    uiObservers.observe('authToken', (token) => {
        const isLoggedIn = !!token;
        // Update auth UI when auth token changes
        updateAuthUI(isLoggedIn);
    }, true);
    
    // Observe current player changes
    uiObservers.observe('gameState.currentPlayer', (currentPlayer) => {
        const playerId = stateManager.get('playerId');
        const isMyTurn = currentPlayer === playerId;
        
        // Update turn time display visibility
        const turnTimeEl = document.getElementById("turnTime");
        const turnTimeContainer = turnTimeEl ? turnTimeEl.closest('.info-item') : null;
        if (turnTimeContainer) {
            if (isMyTurn) {
                turnTimeContainer.classList.remove('hidden');
            } else {
                turnTimeContainer.classList.add('hidden');
            }
        }
    }, true);
    
    // Observe End Turn button visibility
    // This requires observing multiple state paths
    const endTurnBtn = document.getElementById("endTurnBtn");
    if (endTurnBtn) {
        const updateEndTurnVisibility = () => {
            try {
                const playerId = stateManager.get('playerId');
                const gameState = stateManager.get('gameState');
                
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
                
                // Show End Turn button only if:
                // - It's the attacker's turn
                // - It's the current player's turn
                // - Phase is "attack"
                // - There are pending attacks
                // - Game is not finished
                if (isAttacker && isCurrentPlayer && isAttackPhase && hasPendingAttacks && !finished) {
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
        uiObservers.observe('gameState.finished', updateEndTurnVisibility, true);
    }
    
    // Observe game phase changes
    uiObservers.observe('gameState.phase', (phase) => {
        // Phase-specific UI updates can be added here
    }, true);
    
    // Observe game finished state
    uiObservers.observe('gameState.finished', (finished) => {
        const giveUpBtn = document.getElementById("giveUpBtn");
        if (giveUpBtn) {
            giveUpBtn.disabled = finished;
        }
    }, true);
    
    // Observe defender state for Pickup button
    // This requires observing multiple state paths, so we use a custom observer
    const pickUpBtn = document.getElementById("pickUpBtn");
    if (pickUpBtn) {
        const updatePickUpVisibility = () => {
            try {
                const playerId = stateManager.get('playerId');
                const gameState = stateManager.get('gameState');
                
                // Safety check - ensure gameState exists
                if (!gameState) {
                    pickUpBtn.classList.add('hidden');
                    return;
                }
                
                const defenderId = gameState.defenderId;
                const currentPlayer = gameState.currentPlayer;
                const tableCards = gameState.tableCards || {};
                const finished = gameState.finished || false;
                
                const isDefender = defenderId === playerId;
                const isCurrentPlayer = currentPlayer === playerId;
                const hasCommittedCards = Object.keys(tableCards).length > 0;
                
                if (isDefender && isCurrentPlayer && hasCommittedCards && !finished) {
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
        uiObservers.observe('gameState.currentPlayer', updatePickUpVisibility, true);
        uiObservers.observe('gameState.tableCards', updatePickUpVisibility, true);
        uiObservers.observe('gameState.finished', updatePickUpVisibility, true);
    }
}

/**
 * Cleanup all UI observers
 */
export function cleanupUIStateObservers() {
    uiObservers.cleanup();
}

