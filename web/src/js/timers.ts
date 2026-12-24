// Timer management module
// Handles game time and turn time displays

import { state } from './state';

const TURN_TIMEOUT_SECONDS = 30; // Match backend TurnTimeoutDuration

export function formatGameTime(seconds: number) {
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const secs = seconds % 60;
    
    if (hours > 0) {
        return `${hours.toString().padStart(2, '0')}:${minutes.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}`;
    } else {
        return `${minutes.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}`;
    }
}

export interface GameTimeDisplaySlice {
    finished: boolean;
    gameStartTime: number | null;
    elapsedTime: number;
}

/** Patch #gameTime from an explicit slice (no global state read). */
export function patchGameTimeDisplayFromSlice(
    slice: GameTimeDisplaySlice,
    gameTimeEl: HTMLElement | null = document.getElementById("gameTime")
) {
    if (!gameTimeEl) return;

    if (slice.gameStartTime && !slice.finished) {
        const elapsed = Math.floor((Date.now() - slice.gameStartTime) / 1000);
        gameTimeEl.textContent = formatGameTime(elapsed);
    } else if (slice.elapsedTime !== undefined && slice.elapsedTime > 0) {
        gameTimeEl.textContent = formatGameTime(slice.elapsedTime);
    } else {
        gameTimeEl.textContent = "00:00";
    }
}

export function updateGameTimeDisplay() {
    patchGameTimeDisplayFromSlice({
        finished: state.gameState.finished,
        gameStartTime: state.gameState.gameStartTime,
        elapsedTime: state.gameState.elapsedTime,
    });
}

export interface TurnTimeDisplaySlice {
    finished: boolean;
    currentPlayer: string | null;
    playerId: string;
    lastTurnElapsedTimeUpdate: number | null;
    lastTurnElapsedTime: number;
    turnElapsedTime: number;
}

/** Patch #turnTime visibility and countdown from an explicit slice. */
export function patchTurnTimeDisplayFromSlice(
    slice: TurnTimeDisplaySlice,
    turnTimeEl: HTMLElement | null = document.getElementById("turnTime")
) {
    const turnTimeContainer = turnTimeEl ? turnTimeEl.closest(".info-item") : null;
    if (!turnTimeEl) return;

    const isMyTurn = slice.currentPlayer === slice.playerId;

    if (!slice.finished && slice.currentPlayer && isMyTurn) {
        if (turnTimeContainer) {
            turnTimeContainer.classList.remove("hidden");
        }

        let elapsed = 0;
        if (
            slice.lastTurnElapsedTimeUpdate &&
            slice.lastTurnElapsedTime !== undefined
        ) {
            const timeSinceLastUpdate = Math.floor(
                (Date.now() - slice.lastTurnElapsedTimeUpdate) / 1000
            );
            elapsed = slice.lastTurnElapsedTime + timeSinceLastUpdate;
        } else if (
            slice.turnElapsedTime !== undefined &&
            slice.turnElapsedTime >= 0
        ) {
            elapsed = slice.turnElapsedTime;
        }

        const remaining = Math.max(0, TURN_TIMEOUT_SECONDS - elapsed);

        if (remaining >= 60) {
            const minutes = Math.floor(remaining / 60);
            const seconds = remaining % 60;
            turnTimeEl.textContent = `${minutes}:${seconds.toString().padStart(2, "0")}`;
        } else {
            turnTimeEl.textContent = `${remaining}s`;
        }

        turnTimeEl.classList.remove(
            "turn-time-display--normal",
            "turn-time-display--warn",
            "turn-time-display--critical"
        );
        if (remaining <= 5) {
            turnTimeEl.classList.add("turn-time-display--critical");
        } else if (remaining <= 10) {
            turnTimeEl.classList.add("turn-time-display--warn");
        } else {
            turnTimeEl.classList.add("turn-time-display--normal");
        }
    } else {
        if (turnTimeContainer) {
            turnTimeContainer.classList.add("hidden");
        }
    }
}

export function updateTurnTimeDisplay() {
    patchTurnTimeDisplayFromSlice({
        finished: state.gameState.finished,
        currentPlayer: state.gameState.currentPlayer,
        playerId: state.playerId,
        lastTurnElapsedTimeUpdate: state.gameState.lastTurnElapsedTimeUpdate,
        lastTurnElapsedTime: state.gameState.lastTurnElapsedTime,
        turnElapsedTime: state.gameState.turnElapsedTime,
    });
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

