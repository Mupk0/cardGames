// Authentication module
// Handles user registration, login, logout, and session management

import { state, session } from './state.js';
import { log } from './utils.js';
import { connectWebSocket } from './websocket.js';
import { updateAuthUI, syncConnectionBadge } from './ui.js';
import { showError, showSuccess, showWarning } from './notifications.js';
import { handleError, ErrorCategory, ErrorSeverity } from './errorHandler.js';
import { 
    validateLoginForm, 
    validateRegisterForm, 
    clearValidationErrors,
    debounce,
    validateUsername,
    validateEmail,
    validatePassword,
    showFieldError,
    updatePasswordStrength
} from './validation.js';
import { withLoading, preventDoubleSubmission } from './loading.js';

// Debounced register function to prevent multiple submissions
let registerDebounceTimer = null;
export async function register() {
    // Prevent double submission
    return preventDoubleSubmission('register', async () => {
        // Clear any existing debounce timer
        if (registerDebounceTimer) {
            clearTimeout(registerDebounceTimer);
        }
        
        // Validate form before submission
        const validation = validateRegisterForm();
        if (!validation.isValid) {
            return; // Validation errors are already shown inline
        }
        
        const regUsername = document.getElementById("regUsername").value.trim();
        const regEmail = document.getElementById("regEmail").value.trim();
        const regPassword = document.getElementById("regPassword").value;
        
        // Use loading utility to manage button state
        return withLoading('registerBtn', async () => {
            const response = await fetch("/api/register", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ username: regUsername, email: regEmail, password: regPassword })
            });

            const data = await response.json();
            if (data.status === "ok") {
                state.sessionExpired = false;
                state.authToken = data.data.token;
                state.refreshToken = data.data.refresh_token || '';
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
        }, "⏳ Registering...");
    });
}

// Debounced login function to prevent multiple submissions
let loginDebounceTimer = null;
export async function login() {
    // Prevent double submission
    return preventDoubleSubmission('login', async () => {
        // Clear any existing debounce timer
        if (loginDebounceTimer) {
            clearTimeout(loginDebounceTimer);
        }
        
        // Validate form before submission
        const validation = validateLoginForm();
        if (!validation.isValid) {
            return; // Validation errors are already shown inline
        }
        
        const loginUsername = document.getElementById("loginUsername").value.trim();
        const loginPassword = document.getElementById("loginPassword").value;
        
        // Use loading utility to manage button state
        return withLoading('loginBtn', async () => {
            const response = await fetch("/api/login", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ username: loginUsername, password: loginPassword })
            });

            const data = await response.json();
            if (data.status === "ok") {
                state.sessionExpired = false;
                state.authToken = data.data.token;
                state.refreshToken = data.data.refresh_token || '';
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
        }, "⏳ Logging in...");
    });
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
    state.refreshToken = '';
    state.playerId = '';
    state.username = '';
    state.gameState.gameId = null;
    state.isSearchingForGame = false;
    
    // Close WebSocket connection on logout
    if (state.socket) {
        state.socket.close();
        state.socket = null;
    }
    session.clear();
    syncConnectionBadge();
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
    
    // Clear validation errors when switching forms
    clearValidationErrors();
}

export function showLogin() {
    const registerForm = document.getElementById("registerForm");
    const loginForm = document.getElementById("loginForm");
    if (registerForm) registerForm.classList.add("hidden");
    if (loginForm) loginForm.classList.remove("hidden");
    
    // Clear validation errors when switching forms
    clearValidationErrors();
}

/**
 * Initialize real-time validation for form inputs
 */
export function initFormValidation() {
    // Login form validation
    const loginUsername = document.getElementById("loginUsername");
    const loginPassword = document.getElementById("loginPassword");
    
    if (loginUsername) {
        const debouncedValidate = debounce(() => {
            const value = loginUsername.value.trim();
            const validation = validateUsername(value);
            showFieldError('loginUsername', validation.message);
        }, 300);
        
        loginUsername.addEventListener('input', debouncedValidate);
        loginUsername.addEventListener('blur', () => {
            const value = loginUsername.value.trim();
            const validation = validateUsername(value);
            showFieldError('loginUsername', validation.message);
        });
    }
    
    if (loginPassword) {
        const debouncedValidate = debounce(() => {
            const value = loginPassword.value;
            const validation = validatePassword(value);
            showFieldError('loginPassword', validation.message);
        }, 300);
        
        loginPassword.addEventListener('input', debouncedValidate);
        loginPassword.addEventListener('blur', () => {
            const value = loginPassword.value;
            const validation = validatePassword(value);
            showFieldError('loginPassword', validation.message);
        });
    }
    
    // Register form validation
    const regUsername = document.getElementById("regUsername");
    const regEmail = document.getElementById("regEmail");
    const regPassword = document.getElementById("regPassword");
    
    if (regUsername) {
        const debouncedValidate = debounce(() => {
            const value = regUsername.value.trim();
            const validation = validateUsername(value);
            showFieldError('regUsername', validation.message);
        }, 300);
        
        regUsername.addEventListener('input', debouncedValidate);
        regUsername.addEventListener('blur', () => {
            const value = regUsername.value.trim();
            const validation = validateUsername(value);
            showFieldError('regUsername', validation.message);
        });
    }
    
    if (regEmail) {
        const debouncedValidate = debounce(() => {
            const value = regEmail.value.trim();
            const validation = validateEmail(value);
            showFieldError('regEmail', validation.message);
        }, 300);
        
        regEmail.addEventListener('input', debouncedValidate);
        regEmail.addEventListener('blur', () => {
            const value = regEmail.value.trim();
            const validation = validateEmail(value);
            showFieldError('regEmail', validation.message);
        });
    }
    
    if (regPassword) {
        const debouncedValidate = debounce(() => {
            const value = regPassword.value;
            const validation = validatePassword(value);
            showFieldError('regPassword', validation.message);
            updatePasswordStrength('regPassword', validation.strength);
        }, 300);
        
        regPassword.addEventListener('input', debouncedValidate);
        regPassword.addEventListener('blur', () => {
            const value = regPassword.value;
            const validation = validatePassword(value);
            showFieldError('regPassword', validation.message);
            updatePasswordStrength('regPassword', validation.strength);
        });
    }
}

export async function restoreSession() {
    if (session.load()) {
        log("🔄 Restoring session...");
        state.sessionExpired = false;
        updateAuthUI(true);
        connectWebSocket();
    }
}

/** Exchange refresh token for new access + refresh pair. Returns true if session was renewed. */
export async function tryRefreshSession() {
    if (!state.refreshToken) {
        return false;
    }
    try {
        const response = await fetch("/api/refresh", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            credentials: "same-origin",
            body: JSON.stringify({ refresh_token: state.refreshToken })
        });
        const data = await response.json();
        if (data.status === "ok" && data.data && data.data.token) {
            state.authToken = data.data.token;
            if (data.data.refresh_token) {
                state.refreshToken = data.data.refresh_token;
            }
            session.save();
            return true;
        }
    } catch (e) {
        log("Refresh request failed: " + e);
    }
    return false;
}

