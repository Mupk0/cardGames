// State management module
// Manages application state including game state, auth state, and session

export const state = {
    socket: null,
    sessionExpired: false,
    gameState: {
        gameId: null,
        hand: [],
        round: 0,
        deckSize: 0,
        currentPlayer: null,
        attackerId: null,
        defenderId: null,
        phase: "attack",
        trumpCard: null,
        trumpSuit: null,
        tableCards: {},
        pendingAttacks: [],
        players: [],
        finished: false,
        winner: null,
        elapsedTime: 0,
        gameStartTime: null,
        turnElapsedTime: 0,
        lastTurnElapsedTime: 0,
        lastTurnElapsedTimeUpdate: null
    },
    gameTimeInterval: null,
    playerId: '',
    username: '',
    authToken: ''
};

// Session management
export const session = {
    save() {
        if (state.authToken && state.playerId && state.username) {
            localStorage.setItem('authToken', state.authToken);
            localStorage.setItem('playerId', state.playerId);
            localStorage.setItem('username', state.username);
            if (state.gameState.gameId) {
                localStorage.setItem('gameId', state.gameState.gameId);
            }
        }
    },

    load() {
        const token = localStorage.getItem('authToken');
        const pid = localStorage.getItem('playerId');
        const uname = localStorage.getItem('username');
        const gid = localStorage.getItem('gameId');

        if (token && pid && uname) {
            state.authToken = token;
            state.playerId = pid;
            state.username = uname;
            if (gid) {
                state.gameState.gameId = gid;
            }
            return true;
        }
        return false;
    },

    clear() {
        localStorage.removeItem('authToken');
        localStorage.removeItem('playerId');
        localStorage.removeItem('username');
        localStorage.removeItem('gameId');
    },

    clearGame() {
        localStorage.removeItem('gameId');
        state.gameState.gameId = null;
        state.gameState.gameStartTime = null;
        state.gameState.elapsedTime = 0;
        state.gameState.turnElapsedTime = 0;
        state.gameState.lastTurnElapsedTime = 0;
        state.gameState.lastTurnElapsedTimeUpdate = null;
    }
};

