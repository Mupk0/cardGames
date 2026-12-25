// Timer management module
// Handles game time and turn time displays

import { state } from './state';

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
    turnTimeout: number;
}

/** The beginning of the name, for an avatar. */
export function initials(name: string): string {
    return [...name].slice(0, 2).join("").toUpperCase();
}

/** Says whose avatar it is. Outside of the player's turn it shows the beginning of the name. */
export function setAvatarPlayer(avatar: HTMLElement, playerId: string, name: string): void {
    avatar.dataset.player = playerId;
    avatar.dataset.initials = initials(name);
}

function secondsLeft(slice: TurnTimeDisplaySlice): number {
    const elapsed = slice.lastTurnElapsedTimeUpdate
        ? slice.lastTurnElapsedTime + Math.floor((Date.now() - slice.lastTurnElapsedTimeUpdate) / 1000)
        : Math.max(0, slice.turnElapsedTime);
    return Math.max(0, slice.turnTimeout - elapsed);
}

/** Shows the countdown on the avatar of the player whose turn it is. */
export function patchTurnTimeDisplayFromSlice(
    slice: TurnTimeDisplaySlice,
    avatars: Iterable<HTMLElement> = document.querySelectorAll<HTMLElement>(".player-avatar")
) {
    const remaining = secondsLeft(slice);
    const time = remaining >= 60
        ? `${Math.floor(remaining / 60)}:${(remaining % 60).toString().padStart(2, "0")}`
        : `${remaining}`;
    // Only the player's own time is a reason to hurry
    const isMyTurn = slice.currentPlayer === slice.playerId;

    for (const avatar of avatars) {
        const active = !slice.finished && !!slice.currentPlayer && avatar.dataset.player === slice.currentPlayer;
        avatar.textContent = active ? time : avatar.dataset.initials ?? "";
        avatar.setAttribute("aria-hidden", String(!active));
        avatar.style.setProperty("--left", active ? String(remaining / slice.turnTimeout) : "0");
        avatar.classList.toggle("player-avatar--active", active);
        avatar.classList.toggle("player-avatar--warn", active && isMyTurn && remaining <= 10 && remaining > 5);
        avatar.classList.toggle("player-avatar--critical", active && isMyTurn && remaining <= 5);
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
        turnTimeout: state.gameState.turnTimeout,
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
            updateTurnTimeDisplay();
        }
    }, 1000);
}

export function stopGameTimer() {
    if (state.gameTimeInterval) {
        clearInterval(state.gameTimeInterval);
        state.gameTimeInterval = null;
    }
}

