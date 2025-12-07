// Main application entry point
// Imports and initializes all modules

import { state, session } from './js/state.js';
import { register, login, logout, showRegister, showLogin, restoreSession, initFormValidation } from './js/auth.js';
import { connectWebSocket, sendMessage } from './js/websocket.js';
import { toggleSearch, rejoinGame } from './js/lobby.js';
import { playCard, endTurn, pickUp, giveUp, updateGameState } from './js/game.js';
import { toggleGameInfo, updateAuthUI } from './js/ui.js';
import { setupGlobalErrorHandlers } from './js/errorHandler.js';
import { initUIStateObservers } from './js/uiStateObservers.js';
import { initDragAndDrop } from './js/dragDrop.js';

// Make functions available globally for HTML onclick handlers
window.register = register;
window.login = login;
window.logout = logout;
window.showRegister = showRegister;
window.showLogin = showLogin;
window.toggleSearch = toggleSearch;
window.rejoinGame = rejoinGame;
window.playCard = playCard;
window.endTurn = endTurn;
window.pickUp = pickUp;
window.giveUp = giveUp;
window.toggleGameInfo = toggleGameInfo;

// Allow Enter key in login/register forms
document.getElementById("loginUsername")?.addEventListener("keypress", (e) => {
    if (e.key === "Enter") login();
});
document.getElementById("loginPassword")?.addEventListener("keypress", (e) => {
    if (e.key === "Enter") login();
});
document.getElementById("regUsername")?.addEventListener("keypress", (e) => {
    if (e.key === "Enter") register();
});
document.getElementById("regPassword")?.addEventListener("keypress", (e) => {
    if (e.key === "Enter") register();
});

// Restore session when page loads
window.addEventListener("load", () => {
    // Setup global error handlers first
    setupGlobalErrorHandlers();
    
    // Initialize UI state observers
    initUIStateObservers();
    
    // Initialize form validation
    initFormValidation();
    
    // Initialize drag-and-drop functionality
    initDragAndDrop();
    
    // Initialize auth UI (show login form if not logged in)
    // This ensures the auth container is visible on page load
    updateAuthUI(!!state.authToken);
    
    // Then restore session (this will update UI if session exists)
    restoreSession();
});

// Handle page visibility change (user comes back to tab)
document.addEventListener("visibilitychange", async () => {
    if (!document.hidden && state.authToken && state.socket) {
        // Page became visible again, check connection
        if (state.socket.readyState === WebSocket.CLOSED || state.socket.readyState === WebSocket.CLOSING) {
            const { log } = await import('./js/utils.js');
            log("🔄 Connection lost, attempting to reconnect...");
            if (state.gameState.gameId) {
                // Try to reconnect to active game
                connectWebSocket();
            }
        } else if (state.socket.readyState === WebSocket.OPEN && state.gameState.gameId) {
            // Connection is open, refresh game state
            sendMessage({ type: "get_game_state", game_id: state.gameState.gameId });
        }
    }
});
