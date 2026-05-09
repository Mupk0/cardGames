// Timer management module
// Handles game time and turn time displays

import { state } from './state';

const TURN_TIMEOUT_SECONDS = 30; // Match backend TurnTimeoutDuration

export function formatGameTime(seconds) {
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const secs = seconds % 60;
    
    if (hours > 0) {
        return `${hours.toString().padStart(2, '0')}:${minutes.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}`;
    } else {
        return `${minutes.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}`;
    }
}

export function updateGameTimeDisplay() {
    const gameTimeEl = document.getElementById("gameTime");
    if (!gameTimeEl) return;
    
    if (state.gameState.gameStartTime && !state.gameState.finished) {
        // Calculate elapsed time from start time
        const elapsed = Math.floor((Date.now() - state.gameState.gameStartTime) / 1000);
        gameTimeEl.textContent = formatGameTime(elapsed);
    } else if (state.gameState.elapsedTime !== undefined && state.gameState.elapsedTime > 0) {
        // Use server-provided elapsed time (for finished games or initial load)
        gameTimeEl.textContent = formatGameTime(state.gameState.elapsedTime);
    } else {
        gameTimeEl.textContent = "00:00";
    }
}

export function updateTurnTimeDisplay() {
    const turnTimeEl = document.getElementById("turnTime");
    const turnTimeContainer = turnTimeEl ? turnTimeEl.closest('.info-item') : null;
    if (!turnTimeEl) return;
    
    // Only show turn countdown if it's the logged-in user's turn
    const isMyTurn = state.gameState.currentPlayer === state.playerId;
    
    if (!state.gameState.finished && state.gameState.currentPlayer && isMyTurn) {
        // Show turn time for current player (only if it's your turn)
        if (turnTimeContainer) {
            turnTimeContainer.classList.remove("hidden");
        }
        
        // Calculate elapsed time
        let elapsed = 0;
        if (state.gameState.lastTurnElapsedTimeUpdate && state.gameState.lastTurnElapsedTime !== undefined) {
            // Calculate elapsed time from last backend value + time since last update
            const timeSinceLastUpdate = Math.floor((Date.now() - state.gameState.lastTurnElapsedTimeUpdate) / 1000);
            elapsed = state.gameState.lastTurnElapsedTime + timeSinceLastUpdate;
        } else if (state.gameState.turnElapsedTime !== undefined && state.gameState.turnElapsedTime >= 0) {
            // Use server-provided turn elapsed time directly
            elapsed = state.gameState.turnElapsedTime;
        }
        
        // Calculate remaining time (countdown)
        const remaining = Math.max(0, TURN_TIMEOUT_SECONDS - elapsed);
        
        // Format as MM:SS or SS
        if (remaining >= 60) {
            const minutes = Math.floor(remaining / 60);
            const seconds = remaining % 60;
            turnTimeEl.textContent = `${minutes}:${seconds.toString().padStart(2, '0')}`;
        } else {
            turnTimeEl.textContent = `${remaining}s`;
        }
        
        turnTimeEl.classList.remove("turn-time-display--normal", "turn-time-display--warn", "turn-time-display--critical");
        if (remaining <= 5) {
            turnTimeEl.classList.add("turn-time-display--critical");
        } else if (remaining <= 10) {
            turnTimeEl.classList.add("turn-time-display--warn");
        } else {
            turnTimeEl.classList.add("turn-time-display--normal");
        }
    } else {
        // Not your turn, no current player, or game finished - hide turn time
        if (turnTimeContainer) {
            turnTimeContainer.classList.add("hidden");
        }
    }
}

export function startGameTimer() {
    // Clear any existing timer
    if (state.gameTimeInterval) {
        clearInterval(state.gameTimeInterval);
    }
    
    // Update every second
    state.gameTimeInterval = setInterval(() => {
        if (!state.gameState.finished) {
            if (state.gameState.gameStartTime) {
                updateGameTimeDisplay();
            }
            // Update turn countdown only if it's the logged-in user's turn
            if (state.gameState.currentPlayer === state.playerId) {
                updateTurnTimeDisplay();
            }
        }
    }, 1000);
}

export function stopGameTimer() {
    if (state.gameTimeInterval) {
        clearInterval(state.gameTimeInterval);
        state.gameTimeInterval = null;
    }
}

