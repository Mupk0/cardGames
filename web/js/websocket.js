// WebSocket module
// Handles WebSocket connection and message routing

import { state } from './state.js';
import { log } from './utils.js';
import { syncConnectionBadge } from './ui.js';
import { logout, tryRefreshSession } from './auth.js';
import { loadUserStats, getActiveGame, updateLobby, handleNewGame, handleActiveGame, handleUserInfo, handleError } from './lobby.js';
import { updateGameState } from './game.js';
import { handleError as handleErrorCentralized, ErrorCategory, ErrorSeverity } from './errorHandler.js';
import { retryConnection, resetRetryState } from './websocketRetry.js';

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
        resetRetryState(); // Reset retry state on successful connection
        syncConnectionBadge();
        loadUserStats();
        getActiveGame();
    };

    state.socket.onmessage = (event) => {
        try {
            const data = JSON.parse(event.data);
            handleMessage(data);
        } catch (e) {
            handleErrorCentralized(
                e,
                ErrorCategory.NETWORK,
                ErrorSeverity.MEDIUM,
                { type: 'message_parse_error', rawData: event.data?.substring(0, 100) },
                false // Don't show to user for parse errors
            );
        }
    };

    state.socket.onerror = (error) => {
        connectionErrorOccurred = true;
        handleErrorCentralized(
            error,
            ErrorCategory.NETWORK,
            ErrorSeverity.MEDIUM,
            { type: 'websocket_error', readyState: state.socket?.readyState },
            false // Don't show to user here, will be handled in onclose
        );
    };

    state.socket.onclose = (event) => {
        log(`code: ${event.code} type: ${event.type} reason: ${event.reason}`);
        log("❌ Disconnected from server");
        state.isSearchingForGame = false;
        syncConnectionBadge();
        
        // Session superseded: login from another device (4003) — no refresh, no reconnect
        if (event.code === 4003) {
            log("🔒 Session ended: signed in elsewhere (4003)");
            resetRetryState();
            state.sessionExpired = true;
            handleErrorCentralized(
                new Error('You signed in from another device. This session has ended.'),
                ErrorCategory.AUTHENTICATION,
                ErrorSeverity.HIGH,
                { closeCode: event.code, reason: event.reason },
                true
            );
            logout(false);
            return;
        }

        // Token expired (4001): try refresh once, then force logout
        if (event.code === 4001) {
            log("🔒 Access token expired (4001) — attempting refresh");
            resetRetryState();
            (async () => {
                const renewed = await tryRefreshSession();
                if (renewed) {
                    log("✅ Session renewed via refresh token");
                    state.sessionExpired = false;
                    connectWebSocket();
                    return;
                }
                state.sessionExpired = true;
                handleErrorCentralized(
                    new Error('Session expired'),
                    ErrorCategory.AUTHENTICATION,
                    ErrorSeverity.HIGH,
                    { closeCode: event.code, reason: event.reason },
                    true
                );
                logout(true);
            })();
            return;
        }
        
        // Check if connection failed to open (likely unauthorized)
        if ((event.code === 1006 || event.code === 1002) && !connectionOpened && connectionErrorOccurred) {
            log("🔒 Connection failed - likely unauthorized (invalid or missing token)");
            resetRetryState(); // Stop retry attempts
            state.sessionExpired = true;
            handleErrorCentralized(
                new Error('Authentication failed'),
                ErrorCategory.AUTHENTICATION,
                ErrorSeverity.HIGH,
                { closeCode: event.code, reason: event.reason },
                true
            );
            logout(true);
            return;
        }
        
        // Try to reconnect with retry logic if still authenticated and session not expired
        if (state.authToken && !state.sessionExpired) {
            resetRetryState(); // Reset before starting new retry cycle
            
            retryConnection(
                () => {
                    // Connection function
                    if (state.authToken && !state.sessionExpired && (!state.socket || state.socket.readyState === WebSocket.CLOSED)) {
                        log("🔄 Attempting to reconnect...");
                        connectWebSocket();
                    }
                },
                () => {
                    // On success - connection restored
                    log("✅ Connection restored successfully");
                    // Connection status will be updated in onopen
                },
                (error) => {
                    // On failure - all retries exhausted
                    log("❌ Failed to reconnect after all attempts");
                    handleErrorCentralized(
                        error,
                        ErrorCategory.NETWORK,
                        ErrorSeverity.HIGH,
                        { action: 'reconnect_exhausted' },
                        true
                    );
                }
            );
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

