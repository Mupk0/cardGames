// WebSocket module
// Handles WebSocket connection and message routing

import { state } from './state.js';
import { log } from './utils.js';
import { updateConnectionStatus } from './ui.js';
import { logout } from './auth.js';
import { loadUserStats, getActiveGame, updateLobby, handleNewGame, handleActiveGame, handleUserInfo, handleError } from './lobby.js';
import { updateGameState } from './game.js';
import { showError } from './notifications.js';

export function connectWebSocket() {
    if (!state.authToken) {
        log("⚠️ Cannot connect: no authentication token");
        return;
    }

    // If already connected, just check for active game
    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        log("✅ Already connected to server");
        getActiveGame();
        loadUserStats();
        return;
    }

    // If connection is in progress, wait
    if (state.socket && state.socket.readyState === WebSocket.CONNECTING) {
        log("⏳ Connection in progress...");
        return;
    }

    log("🔌 Connecting to server for session management...");
    const wsUrl = `ws://${location.host}/ws?token=${encodeURIComponent(state.authToken)}`;
    state.socket = new WebSocket(wsUrl);
    
    // Track if connection opened successfully
    let connectionOpened = false;
    let connectionErrorOccurred = false;

    state.socket.onopen = () => {
        connectionOpened = true;
        log("✅ Connected to server");
        updateConnectionStatus(true);
        loadUserStats();
        getActiveGame();
    };

    state.socket.onmessage = (event) => {
        try {
            const data = JSON.parse(event.data);
            handleMessage(data);
        } catch (e) {
            log(`❌ Error parsing message: ${e.message}`);
        }
    };

    state.socket.onerror = (error) => {
        connectionErrorOccurred = true;
        log(`❌ WebSocket error: ${error}`);
    };

    state.socket.onclose = (event) => {
        log(`code: ${event.code} type: ${event.type} reason: ${event.reason}`);
        log("❌ Disconnected from server");
        updateConnectionStatus(false);
        
        // Check if close code indicates token expiration (4001)
        if (event.code === 4001) {
            log("🔒 Session expired - token expired (close code: 4001)");
            state.sessionExpired = true;
            logout(true);
            return;
        }
        
        // Check if connection failed to open (likely unauthorized)
        if ((event.code === 1006 || event.code === 1002) && !connectionOpened && connectionErrorOccurred) {
            log("🔒 Connection failed - likely unauthorized (invalid or missing token)");
            state.sessionExpired = true;
            logout(true);
            showError("Authentication failed. Please log in again.");
            return;
        }
        
        // Try to reconnect after a delay if still authenticated and session not expired
        if (state.authToken && !state.sessionExpired) {
            setTimeout(() => {
                if (state.authToken && !state.sessionExpired && (!state.socket || state.socket.readyState === WebSocket.CLOSED)) {
                    log("🔄 Attempting to reconnect...");
                    connectWebSocket();
                }
            }, 3000);
        }
    };
}

export function sendMessage(message) {
    if (state.socket && state.socket.readyState === WebSocket.OPEN) {
        state.socket.send(JSON.stringify(message));
        return true;
    }
    return false;
}

function handleMessage(data) {
    switch (data.type) {
        case "lobby_update":
            updateLobby(data.lobby_players || []);
            break;
        case "new_game":
            handleNewGame(data.game_id);
            break;
        case "game_state":
            updateGameState(data);
            break;
        case "error":
            handleError(data);
            break;
        case "user_info":
            handleUserInfo(data);
            break;
        case "active_game":
            handleActiveGame(data);
            break;
        default:
            log(`📥 Unknown message type: ${data.type}`);
    }
}

