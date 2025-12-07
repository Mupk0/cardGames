// UI update functions module
// Handles UI state updates and DOM manipulation

import { state } from './state.js';

export function updateAuthUI(isLoggedIn) {
    if (isLoggedIn) {
        document.getElementById("loginForm").style.display = "none";
        document.getElementById("registerForm").style.display = "none";
        document.getElementById("userInfo").style.display = "block";
        document.getElementById("currentUsername").textContent = state.username;
        document.getElementById("connectionSection").style.display = "block";
        // Show search button by default (will be hidden if active game found)
        const searchBtn = document.getElementById("searchBtn");
        if (searchBtn) {
            searchBtn.style.display = "block";
        }
    } else {
        document.getElementById("loginForm").style.display = "block";
        document.getElementById("registerForm").style.display = "none";
        document.getElementById("userInfo").style.display = "none";
        document.getElementById("connectionSection").style.display = "none";
        document.getElementById("gameSection").style.display = "none";
        // Hide active game notices
        document.getElementById("activeGameNotice").style.display = "none";
        // Show search button (no active game after logout)
        const searchBtn = document.getElementById("searchBtn");
        if (searchBtn) {
            searchBtn.style.display = "block";
        }
    }
}

export function updateConnectionStatus(connected) {
    const statusEl = document.getElementById("connectionStatus");
    if (connected) {
        statusEl.textContent = "Connected";
        statusEl.className = "status-badge ready";
    } else {
        statusEl.textContent = "Disconnected";
        statusEl.className = "status-badge waiting";
    }
}

export function toggleGameInfo() {
    const gameInfoContainer = document.getElementById("gameInfoContainer");
    const toggleBtn = document.getElementById("toggleGameInfoBtn");
    
    if (gameInfoContainer && toggleBtn) {
        const isVisible = gameInfoContainer.style.display !== "none";
        gameInfoContainer.style.display = isVisible ? "none" : "";
        toggleBtn.textContent = isVisible ? "Show Info" : "Hide Info";
    }
}

