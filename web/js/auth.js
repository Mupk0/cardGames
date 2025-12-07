// Authentication module
// Handles user registration, login, logout, and session management

import { state, session } from './state.js';
import { log } from './utils.js';
import { connectWebSocket } from './websocket.js';
import { updateAuthUI } from './ui.js';
import { showError, showSuccess, showWarning } from './notifications.js';
import { handleError, ErrorCategory, ErrorSeverity } from './errorHandler.js';

export async function register() {
    const regUsername = document.getElementById("regUsername").value.trim();
    const regEmail = document.getElementById("regEmail").value.trim();
    const regPassword = document.getElementById("regPassword").value;

    if (!regUsername || !regPassword) {
        showError("Username and password are required");
        return;
    }

    if (regPassword.length < 6) {
        showError("Password must be at least 6 characters");
        return;
    }

    try {
        const response = await fetch("/api/register", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ username: regUsername, email: regEmail, password: regPassword })
        });

        const data = await response.json();
        if (data.status === "ok") {
            state.sessionExpired = false;
            state.authToken = data.data.token;
            state.playerId = data.data.user_id;
            state.username = data.data.username;
            session.save();
            updateAuthUI(true);
            log("✅ Registration successful");
            showSuccess("Registration successful!");
            connectWebSocket();
        } else {
            showError("Registration failed: " + data.message);
        }
    } catch (error) {
        handleError(
            error,
            ErrorCategory.NETWORK,
            ErrorSeverity.MEDIUM,
            { action: 'register', username: regUsername },
            true
        );
    }
}

export async function login() {
    const loginUsername = document.getElementById("loginUsername").value.trim();
    const loginPassword = document.getElementById("loginPassword").value;

    if (!loginUsername || !loginPassword) {
        showError("Username and password are required");
        return;
    }

    try {
        const response = await fetch("/api/login", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ username: loginUsername, password: loginPassword })
        });

        const data = await response.json();
        if (data.status === "ok") {
            state.sessionExpired = false;
            state.authToken = data.data.token;
            state.playerId = data.data.user_id;
            state.username = data.data.username;
            session.save();
            updateAuthUI(true);
            log("✅ Login successful");
            showSuccess("Login successful!");
            connectWebSocket();
        } else {
            showError("Login failed: " + data.message);
        }
    } catch (error) {
        handleError(
            error,
            ErrorCategory.NETWORK,
            ErrorSeverity.MEDIUM,
            { action: 'login', username: loginUsername },
            true
        );
    }
}

export function logout(isExpired = false) {
    state.sessionExpired = true;
    
    // Send leave_lobby message to server (only if not expired, as connection may be closed)
    if (!isExpired && state.socket && state.socket.readyState === WebSocket.OPEN) {
        state.socket.send(JSON.stringify({ type: "leave_lobby" }));
    } else if (isExpired) {
        log("⚠️ Session expired - skipping leave_lobby message");
    } else {
        log("⚠️ Could not connect to verify session");
    }
    
    state.authToken = '';
    state.playerId = '';
    state.username = '';
    state.gameState.gameId = null;
    
    // Close WebSocket connection on logout
    if (state.socket) {
        state.socket.close();
        state.socket = null;
    }
    session.clear();
    updateAuthUI(false);
    log("🚪 Logged out");
    
    // Show appropriate message based on logout reason
    if (isExpired) {
        showWarning("Your session has expired. Please log in again.");
    }
}

export function showRegister() {
    const loginForm = document.getElementById("loginForm");
    const registerForm = document.getElementById("registerForm");
    if (loginForm) loginForm.classList.add("hidden");
    if (registerForm) registerForm.classList.remove("hidden");
}

export function showLogin() {
    const registerForm = document.getElementById("registerForm");
    const loginForm = document.getElementById("loginForm");
    if (registerForm) registerForm.classList.add("hidden");
    if (loginForm) loginForm.classList.remove("hidden");
}

export async function restoreSession() {
    if (session.load()) {
        log("🔄 Restoring session...");
        state.sessionExpired = false;
        updateAuthUI(true);
        connectWebSocket();
    }
}

