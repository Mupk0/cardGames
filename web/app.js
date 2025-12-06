let socket = null;
let sessionExpired = false; // Flag to track if session expired (prevents reconnection)
let gameState = {
    gameId: null,
    hand: [],
    round: 0,
    deckSize: 0,
    currentPlayer: null,
    attackerId: null,
    defenderId: null,
    phase: "attack", // "attack", "defend", "pickup"
    trumpSuit: null, // "S", "H", "D", "C"
    tableCards: {}, // Map of attack card -> defend card (empty string if not defended) - committed cards on board
    pendingAttacks: [], // cards selected by attacker but not yet committed
    players: [],
    finished: false,
    winner: null,
    elapsedTime: 0, // Elapsed time in seconds
    gameStartTime: null, // Timestamp when game started (for client-side timer)
    turnElapsedTime: 0, // Elapsed time in seconds for current player's turn (from backend)
    lastTurnElapsedTime: 0, // Last turn elapsed time value from backend (for interpolation)
    lastTurnElapsedTimeUpdate: null // Timestamp when last turn elapsed time was received from backend
};
let gameTimeInterval = null; // Interval for updating game time display
let playerId = '';
let username = '';
let authToken = '';

// LocalStorage functions
function saveSession() {
    if (authToken && playerId && username) {
        localStorage.setItem('authToken', authToken);
        localStorage.setItem('playerId', playerId);
        localStorage.setItem('username', username);
        if (gameState.gameId) {
            localStorage.setItem('gameId', gameState.gameId);
        }
    }
}

function loadSession() {
    const token = localStorage.getItem('authToken');
    const pid = localStorage.getItem('playerId');
    const uname = localStorage.getItem('username');
    const gid = localStorage.getItem('gameId');

    if (token && pid && uname) {
        authToken = token;
        playerId = pid;
        username = uname;
        if (gid) {
            gameState.gameId = gid;
        }
        return true;
    }
    return false;
}

function clearSession() {
    localStorage.removeItem('authToken');
    localStorage.removeItem('playerId');
    localStorage.removeItem('username');
    localStorage.removeItem('gameId');
}

function clearGameSession() {
    // Clear only game-related data, keep auth session
    localStorage.removeItem('gameId');
    gameState.gameId = null;
    // Stop game timer
    stopGameTimer();
    gameState.gameStartTime = null;
    gameState.elapsedTime = 0;
    gameState.turnElapsedTime = 0;
    gameState.lastTurnElapsedTime = 0;
    gameState.lastTurnElapsedTimeUpdate = null;
}

// Restore session on page load
async function restoreSession() {
    if (loadSession()) {
        log("🔄 Restoring session...");
        sessionExpired = false; // Reset expired flag on page load
        updateAuthUI(true);
        // Connect WebSocket for session management
        connectWebSocket();
    }
}

// Connect WebSocket for session management (separate from search game)
function connectWebSocket() {
    if (!authToken) {
        log("⚠️ Cannot connect: no authentication token");
        return;
    }

    // If already connected, just check for active game
    if (socket && socket.readyState === WebSocket.OPEN) {
        log("✅ Already connected to server");
        getActiveGame();
        loadUserStats();
        return;
    }

    // If connection is in progress, wait
    if (socket && socket.readyState === WebSocket.CONNECTING) {
        log("⏳ Connection in progress...");
        return;
    }

    log("🔌 Connecting to server for session management...");
    const wsUrl = `ws://${location.host}/ws?token=${encodeURIComponent(authToken)}`;
    socket = new WebSocket(wsUrl);
    
    // Track if connection opened successfully
    let connectionOpened = false;
    let connectionErrorOccurred = false;

    socket.onopen = () => {
        connectionOpened = true;
        log("✅ Connected to server");
        updateConnectionStatus(true);
        // Start connection checker when socket opens
        // startConnectionChecker();
        // Load user statistics
        loadUserStats();
        // Check for active game
        getActiveGame();
    };

    socket.onmessage = (event) => {
        try {
            const data = JSON.parse(event.data);
            handleMessage(data);
        } catch (e) {
            log(`❌ Error parsing message: ${e.message}`);
        }
    };

    socket.onerror = (error) => {
        connectionErrorOccurred = true;
        log(`❌ WebSocket error: ${error}`);
        // If error occurs before connection opens, it might be unauthorized
        // We'll check in onclose if connection never opened
    };

    socket.onclose = (event) => {
        log(`code: ${event.code} type: ${event.type} reason: ${event.reason}`);
        log("❌ Disconnected from server");
        updateConnectionStatus(false);
        
        // Check if close code indicates token expiration (4001)
        // WebSocket close codes 4000-4999 are reserved for application-specific use
        if (event.code === 4001) {
            log("🔒 Session expired - token expired (close code: 4001)");
            sessionExpired = true; // Set flag to prevent reconnection
            logout(true); // Logout user due to token expiration
            return; // Don't attempt reconnection
        }
        
        // Check if connection failed to open (likely unauthorized)
        // Close code 1006 = Abnormal closure (no close frame received)
        // This often happens when HTTP 401 is returned before WebSocket upgrade
        // Also check if connection never opened and error occurred
        if ((event.code === 1006 || event.code === 1002) && !connectionOpened && connectionErrorOccurred) {
            log("🔒 Connection failed - likely unauthorized (invalid or missing token)");
            sessionExpired = true; // Set flag to prevent reconnection
            logout(true); // Logout user due to unauthorized access
            alert("Authentication failed. Please log in again.");
            return; // Don't attempt reconnection
        }
        
        // Try to reconnect after a delay if still authenticated and session not expired
        if (authToken && !sessionExpired) {
            setTimeout(() => {
                if (authToken && !sessionExpired && (!socket || socket.readyState === WebSocket.CLOSED)) {
                    log("🔄 Attempting to reconnect...");
                    connectWebSocket();
                }
            }, 3000);
        }
    };
}

// Check for active game
function getActiveGame() {
    if (socket && socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: "get_active_game" }));
    } else {
        log("⚠️ Not connected, cannot check for active game");
    }
}

// Rejoin active game
async function rejoinGame() {
    if (!authToken) {
        alert("Please login first");
        return;
    }

    // Check for active game first
    await getActiveGame();
    if (!gameState.gameId) {
        alert("No active game found. The game may have finished.");
        // Clear any stale game ID
        gameState.gameId = null;
        clearGameSession();
        return;
    }

    // Hide auth notice since we're rejoining

    // Connect to WebSocket if not already connected
    if (!socket || socket.readyState !== WebSocket.OPEN) {
        doStartSearch();
    } else {
        // Already connected, show game section and request game state
        if (gameState.gameId) {
            log("🔄 Rejoining game: " + gameState.gameId);
            document.getElementById("gameSection").style.display = "block";
            document.getElementById("gameId").textContent = gameState.gameId;

            socket.send(JSON.stringify({ type: "get_game_state", game_id: gameState.gameId }));
        }
    }
}

// Auth functions
function showRegister() {
    document.getElementById("loginForm").style.display = "none";
    document.getElementById("registerForm").style.display = "block";
}

function showLogin() {
    document.getElementById("registerForm").style.display = "none";
    document.getElementById("loginForm").style.display = "block";
}

async function register() {
    const regUsername = document.getElementById("regUsername").value.trim();
    const regEmail = document.getElementById("regEmail").value.trim();
    const regPassword = document.getElementById("regPassword").value;

    if (!regUsername || !regPassword) {
        alert("Username and password are required");
        return;
    }

    if (regPassword.length < 6) {
        alert("Password must be at least 6 characters");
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
            sessionExpired = false; // Reset expired flag on successful registration
            authToken = data.data.token;
            playerId = data.data.user_id;
            username = data.data.username;
            saveSession();
            updateAuthUI(true);
            log("✅ Registration successful");
            // Connect WebSocket for session management
            connectWebSocket();
        } else {
            alert("Registration failed: " + data.message);
        }
    } catch (error) {
        alert("Error: " + error.message);
        log("❌ Registration error: " + error.message);
    }
}

async function login() {
    const loginUsername = document.getElementById("loginUsername").value.trim();
    const loginPassword = document.getElementById("loginPassword").value;

    if (!loginUsername || !loginPassword) {
        alert("Username and password are required");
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
            sessionExpired = false; // Reset expired flag on successful login
            authToken = data.data.token;
            playerId = data.data.user_id;
            username = data.data.username;
            saveSession();
            updateAuthUI(true);
            log("✅ Login successful");
            // Connect WebSocket for session management
            connectWebSocket();
        } else {
            alert("Login failed: " + data.message);
        }
    } catch (error) {
        alert("Error: " + error.message);
        log("❌ Login error: " + error.message);
    }
}

function logout(isExpired = false) {
    // Set session expired flag to prevent reconnection
    sessionExpired = true;
    
    // Send leave_lobby message to server (only if not expired, as connection may be closed)
    if (!isExpired && socket && socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: "leave_lobby" }));
    } else if (isExpired) {
        log("⚠️ Session expired - skipping leave_lobby message");
    } else {
        log("⚠️ Could not connect to verify session");
    }
    
    authToken = '';
    playerId = '';
    username = '';
    gameState.gameId = null;
    // Stop game timer on logout
    stopGameTimer();
    gameState.gameStartTime = null;
    gameState.elapsedTime = 0;
    // Close WebSocket connection on logout
    if (socket) {
        socket.close();
        socket = null;
    }
    clearSession();
    updateAuthUI(false);
    log("🚪 Logged out");
    
    // Show appropriate message based on logout reason
    if (isExpired) {
        alert("Your session has expired. Please log in again.");
    }
}

function updateAuthUI(isLoggedIn) {
    if (isLoggedIn) {
        document.getElementById("loginForm").style.display = "none";
        document.getElementById("registerForm").style.display = "none";
        document.getElementById("userInfo").style.display = "block";
        document.getElementById("currentUsername").textContent = username;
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

// Load user statistics
function loadUserStats() {
    if (!authToken) {
        log("⚠️ Could load stats without auth");
        return;
    }

    if (socket && socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: "get_user_info" }));
    } else {
        log("⚠️ Could not connect to verify session");
    }
}

function log(msg) {
    const logDiv = document.getElementById("log");
    const time = new Date().toLocaleTimeString();
    logDiv.innerHTML += `[${time}] ${msg}<br>`;
    logDiv.scrollTop = logDiv.scrollHeight;
}

function toggleSearch() {
    const searchBtn = document.getElementById("searchBtn");
    const isSearching = searchBtn.textContent.includes("Cancel");
    
    if (isSearching) {
        // Cancel search
        stopSearch();
    } else {
        // Start search
        startConnectWebSocket();
        doStartSearch();
    }
}

function startConnectWebSocket() {
    if (!authToken) {
        alert("Please login first");
        return;
    }

    // Ensure WebSocket is connected (for session management)
    if (!socket || socket.readyState !== WebSocket.OPEN) {
        log("⚠️ Not connected to server, connecting first...");
        connectWebSocket();
        if (socket && socket.readyState === WebSocket.CLOSED) {
            log("❌ Failed to connect to server");
        }
    }
}

// Helper function to update search button state
function updateSearchButton(text, background, display) {
    const searchBtn = document.getElementById("searchBtn");
    if (searchBtn) {
        if (text !== undefined) searchBtn.textContent = text;
        if (background !== undefined) searchBtn.style.background = background;
        if (display !== undefined) searchBtn.style.display = display;
    }
}

function doStartSearch() {
    // Update button to "Cancel Search" state
    updateSearchButton("❌ Cancel Search", "#dc2626", "block");

    // Send set_ready message to join lobby
    if (socket && socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: "set_ready", ready: true }));
        log("🔍 Searching for game...");
    } else {
        log("❌ Cannot start search: not connected");
    }
}

function stopSearch() {
    // Send set_ready message to leave lobby
    if (socket && socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: "set_ready", ready: false }));
        log("❌ Search canceled");
    }

    // Reset button to "Search Game" state
    updateSearchButton("🔍 Search Game", "#3b82f6", "block");

    // Clear search status
    document.getElementById("searchStatus").textContent = "";

    // Hide game section when canceling search (if no active game)
    if (!gameState.gameId) {
        document.getElementById("gameSection").style.display = "none";
    }
}


function pickUp() {
    if (!socket || socket.readyState !== WebSocket.OPEN) {
        alert("Not connected to server");
        return;
    }

    if (!gameState.gameId) {
        alert("No active game");
        return;
    }

    if (gameState.finished) {
        alert("Game is already finished");
        return;
    }

    // Defender can pick up cards during defend or pickup phase
    const isDefender = gameState.defenderId === playerId;
    
    if (!isDefender) {
        alert("You can only pick up cards when you are the defender and in defend or pickup phase");
        return;
    }

    // Check if there are cards on the board
    const hasCommittedCards = gameState.tableCards && Object.keys(gameState.tableCards).length > 0;
    const hasPendingAttacks = gameState.pendingAttacks && gameState.pendingAttacks.length > 0;
    
    if (!hasCommittedCards && !hasPendingAttacks) {
        alert("No cards on the board to pick up");
        return;
    }

    socket.send(JSON.stringify({ type: "pickup" }));

    log("📥 Picking up all cards from the board");
}

function giveUp() {
    if (!socket || socket.readyState !== WebSocket.OPEN) {
        alert("Not connected to server");
        return;
    }

    if (!gameState.gameId) {
        alert("No active game");
        return;
    }

    if (gameState.finished) {
        alert("Game is already finished");
        return;
    }

    socket.send(JSON.stringify({ type: "give_up" }));

    log("🏳️ You gave up. Game will end...");
    
    // Disable give up button immediately to prevent multiple clicks
    const giveUpBtn = document.getElementById("giveUpBtn");
    if (giveUpBtn) {
        giveUpBtn.disabled = true;
        giveUpBtn.style.opacity = "0.5";
        giveUpBtn.style.cursor = "not-allowed";
    }
    
    // Statistics will be updated when we receive the game_state with finished=true
    // But also refresh after a delay to ensure we get the latest
    setTimeout(loadUserStats, 1000);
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
            log(`❌ Error: ${data.message}`);
            const errorMsg = data.message ? data.message.toLowerCase() : "";
            
            // Check if error is due to session expiration
            if (errorMsg.includes("session has expired") || 
                errorMsg.includes("expired") || 
                errorMsg.includes("please log in again")) {
                log("🔒 Session expired - logging out...");
                sessionExpired = true; // Set flag to prevent reconnection
                logout(true); // Pass true to indicate it's due to expiration
            } 
            // Check if error is due to user not found
            else if (errorMsg.includes("user not found") || 
                     errorMsg.includes("user_not_found") ||
                     errorMsg.includes("player not found") ||
                     errorMsg.includes("player_not_found")) {
                log("🔒 User not found - logging out...");
                sessionExpired = true; // Set flag to prevent reconnection
                logout(true); // Pass true to indicate it's due to user not found
                alert("Your account was not found. Please log in again.");
            } 
            else {
                alert(data.message);
            }
            break;
        case "user_info":
            if (data.data) {
                const wins = parseInt(data.data.wins) || 0;
                const losses = parseInt(data.data.losses) || 0;

                const winsEl = document.getElementById("userWins");
                const lossesEl = document.getElementById("userLosses");

                if (winsEl && lossesEl) {
                    winsEl.textContent = wins;
                    lossesEl.textContent = losses;
                    log(`📊 Statistics updated: ${wins} wins, ${losses} losses`);
                }
            }
            break;
        case "active_game":
            if (data.data && data.data.game_id) {
                const gameId = data.data.game_id;
                log("🎮 Found active game: " + gameId);

                gameState.gameId = gameId;
                saveSession();

                // Show active game notice
                document.getElementById("activeGameNotice").style.display = "block";

                // Hide search button since we have an active game
                updateSearchButton("", undefined, "none");
            } else {
                // No active game
                gameState.gameId = null;
                clearGameSession();
                document.getElementById("activeGameNotice").style.display = "none";

                // Show search button since there's no active game
                updateSearchButton("🔍 Search Game", "#3b82f6", "block");
            }
            break;
        default:
            log(`📥 Unknown message type: ${data.type}`);
    }
}

function updateLobby(players) {
    // Update search status with player count
    const searchStatusEl = document.getElementById("searchStatus");
    const totalPlayersCounter = players.length;
    const readyPlayers = players.filter(p => p.ready);
    const readyPlayersCounter = readyPlayers.length;
    // Update search status
    if (readyPlayersCounter === 0) {
        searchStatusEl.textContent = `${totalPlayersCounter} total online`;
    } else {
        searchStatusEl.textContent = `🔍 ${readyPlayersCounter} searching for game`;
    }

}

function handleNewGame(gameId) {
    log(`🎮 Game found! Starting game: ${gameId}`);
    gameState.gameId = gameId;
    saveSession(); // Save game ID to localStorage
    
    // Initialize game time
    gameState.gameStartTime = Date.now();
    gameState.elapsedTime = 0;
    gameState.turnElapsedTime = 0;
    gameState.lastTurnElapsedTime = 0;
    gameState.lastTurnElapsedTimeUpdate = null;
    startGameTimer();
    
    // Hide active game notice (we're already in the game)
    document.getElementById("activeGameNotice").style.display = "none";
    
    // Hide search button since we're in an active game
    updateSearchButton("", undefined, "none");
    
    // Clear search status
    document.getElementById("searchStatus").textContent = "✅ Game found! Starting...";
    
    document.getElementById("gameId").textContent = gameId;
    document.getElementById("gameSection").style.display = "block";
    
    // If this is a reconnection, the server will send game_state automatically
    // Only request game state if we don't receive it within a reasonable time
    // The server sends game_state after new_game on reconnect, so we wait for it
}

// Format time in seconds to HH:MM:SS or MM:SS format
function formatGameTime(seconds) {
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const secs = seconds % 60;
    
    if (hours > 0) {
        return `${hours.toString().padStart(2, '0')}:${minutes.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}`;
    } else {
        return `${minutes.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}`;
    }
}

// Update game time display
function updateGameTimeDisplay() {
    const gameTimeEl = document.getElementById("gameTime");
    if (!gameTimeEl) return;
    
    if (gameState.gameStartTime && !gameState.finished) {
        // Calculate elapsed time from start time
        const elapsed = Math.floor((Date.now() - gameState.gameStartTime) / 1000);
        gameTimeEl.textContent = formatGameTime(elapsed);
    } else if (gameState.elapsedTime !== undefined && gameState.elapsedTime > 0) {
        // Use server-provided elapsed time (for finished games or initial load)
        gameTimeEl.textContent = formatGameTime(gameState.elapsedTime);
    } else {
        gameTimeEl.textContent = "00:00";
    }
}

function updateTurnTimeDisplay() {
    const turnTimeEl = document.getElementById("turnTime");
    const turnTimeContainer = turnTimeEl ? turnTimeEl.closest('.info-item') : null;
    if (!turnTimeEl) return;
    
    // Only show turn time if it's the current player's turn (logged-in user's turn)
    const isMyTurn = gameState.currentPlayer === playerId;
    
    if (!gameState.finished && gameState.currentPlayer && isMyTurn) {
        // It's the logged-in user's turn - show turn time
        if (turnTimeContainer) {
            turnTimeContainer.style.display = '';
        }
        
        // Use backend value as source of truth, with client-side interpolation for smooth updates
        if (gameState.lastTurnElapsedTimeUpdate && gameState.lastTurnElapsedTime !== undefined) {
            // Calculate elapsed time from last backend value + time since last update
            const timeSinceLastUpdate = Math.floor((Date.now() - gameState.lastTurnElapsedTimeUpdate) / 1000);
            const elapsed = gameState.lastTurnElapsedTime + timeSinceLastUpdate;
            turnTimeEl.textContent = formatGameTime(elapsed);
        } else if (gameState.turnElapsedTime !== undefined && gameState.turnElapsedTime >= 0) {
            // Use server-provided turn elapsed time directly
            turnTimeEl.textContent = formatGameTime(gameState.turnElapsedTime);
        } else {
            turnTimeEl.textContent = "00:00";
        }
    } else {
        // Not the logged-in user's turn, no current player, or game finished - hide turn time
        if (turnTimeContainer) {
            turnTimeContainer.style.display = 'none';
        }
    }
}

// Start the game timer interval
function startGameTimer() {
    // Clear any existing timer
    if (gameTimeInterval) {
        clearInterval(gameTimeInterval);
    }
    
    // Update every second
    gameTimeInterval = setInterval(() => {
        if (!gameState.finished) {
            if (gameState.gameStartTime) {
                updateGameTimeDisplay();
            }
            // Only update turn time if it's the logged-in user's turn
            if (gameState.currentPlayer === playerId) {
                updateTurnTimeDisplay();
            }
        }
    }, 1000);
}

// Stop the game timer
function stopGameTimer() {
    if (gameTimeInterval) {
        clearInterval(gameTimeInterval);
        gameTimeInterval = null;
    }
}

function updateGameState(data) {
    // Update finished status
    if (data.finished !== undefined) {
        gameState.finished = data.finished;
    }
    
    // Update game ID if provided
    if (data.game_id) {
        gameState.gameId = data.game_id;
        if (!data.finished) {
            saveSession(); // Save game ID when we receive game state (only if not finished)
        }
    }
    
    // Update all game state fields
    if (data.hand) gameState.hand = data.hand;
    if (data.round !== undefined) gameState.round = data.round;
    if (data.deck_size !== undefined) gameState.deckSize = data.deck_size;
    if (data.current_player !== undefined) {
        const previousCurrentPlayer = gameState.currentPlayer;
        gameState.currentPlayer = data.current_player;
        
        // If current player changed, reset turn time tracking
        if (data.current_player !== previousCurrentPlayer) {
            if (data.current_player) {
                // New current player - reset turn time tracking
                gameState.lastTurnElapsedTime = 0;
                gameState.lastTurnElapsedTimeUpdate = null;
            } else {
                // No current player - clear turn time tracking
                gameState.turnElapsedTime = 0;
                gameState.lastTurnElapsedTime = 0;
                gameState.lastTurnElapsedTimeUpdate = null;
            }
        }
        
        // Update turn time display only if it's the logged-in user's turn
        if (data.current_player === playerId) {
            updateTurnTimeDisplay();
        } else {
            // Not the logged-in user's turn - hide turn time
            const turnTimeEl = document.getElementById("turnTime");
            const turnTimeContainer = turnTimeEl ? turnTimeEl.closest('.info-item') : null;
            if (turnTimeContainer) {
                turnTimeContainer.style.display = 'none';
            }
        }
    }
    if (data.attacker_id) gameState.attackerId = data.attacker_id;
    if (data.defender_id) gameState.defenderId = data.defender_id;
    if (data.phase) gameState.phase = data.phase;
    if (data.trump_suit) gameState.trumpSuit = data.trump_suit;
    if (data.table_cards) gameState.tableCards = data.table_cards;
    if (data.pending_attacks) gameState.pendingAttacks = data.pending_attacks;
    if (data.players) gameState.players = data.players;
    if (data.winner !== undefined) gameState.winner = data.winner;
    
    // Update elapsed time and set game start time for client-side timer
    if (data.elapsed_time !== undefined) {
        gameState.elapsedTime = data.elapsed_time;
        // Set game start time based on elapsed time (calculate backwards from now)
        if (gameState.gameStartTime === null && data.elapsed_time > 0) {
            gameState.gameStartTime = Date.now() - (data.elapsed_time * 1000);
        } else if (gameState.gameStartTime === null && data.elapsed_time === 0) {
            // Game just started
            gameState.gameStartTime = Date.now();
        }
        updateGameTimeDisplay();
    }
    
    // Update turn elapsed time from backend (source of truth)
    if (data.turn_elapsed_time !== undefined) {
        // Store backend value as source of truth
        gameState.turnElapsedTime = data.turn_elapsed_time;
        gameState.lastTurnElapsedTime = data.turn_elapsed_time;
        gameState.lastTurnElapsedTimeUpdate = Date.now();
        
        // Only update display if it's the logged-in user's turn
        if (data.current_player === playerId) {
            updateTurnTimeDisplay();
        } else {
            // Not the logged-in user's turn or no current player - hide turn time
            const turnTimeEl = document.getElementById("turnTime");
            const turnTimeContainer = turnTimeEl ? turnTimeEl.closest('.info-item') : null;
            if (turnTimeContainer) {
                turnTimeContainer.style.display = 'none';
            }
            // Reset turn time tracking when not user's turn
            gameState.lastTurnElapsedTime = 0;
            gameState.lastTurnElapsedTimeUpdate = null;
        }
    }

    // Handle finished game
    if (data.finished) {
        // Stop the game timer
        stopGameTimer();
        
        // Update final elapsed time
        if (data.elapsed_time !== undefined) {
            gameState.elapsedTime = data.elapsed_time;
            updateGameTimeDisplay();
        }
        
        // Clear session and don't save game ID for finished games
        clearGameSession();
        document.getElementById("activeGameNotice").style.display = "none";
        
        // Show game section to display final state
        document.getElementById("gameSection").style.display = "block";
        if (gameState.gameId) {
            document.getElementById("gameId").textContent = gameState.gameId;
        }
        
        // Render final game state
        renderGame();
        
        log("🏁 Game finished! Updating statistics...");
        
        // Check if it's a draw (empty winner ID)
        if (!data.winner || data.winner === "") {
            const finishMessage = "🤝 Draw! Both players successfully finished with no cards remaining.";
            log(finishMessage);
            alert(finishMessage);
            // Update user statistics (no change for draws)
            setTimeout(() => {
                loadUserStats();
            }, 500);
            return;
        }
        
        // In Durak, the "winner" field stores the loser (durak) ID
        const loserId = data.winner;
        const loser = data.players ? data.players.find(p => p.id === loserId) : null;
        const loserName = loser ? (loser.username || loserId) : (loserId || "Unknown");
        
        // Determine finish message - check if it was a give up or normal finish
        let finishMessage;
        if (loserId === playerId) {
            // Current player lost
            if (data.phase === "finished" && gameState.phase === "finished") {
                // Check if player gave up (phase would be "finished" immediately)
                finishMessage = "😔 You lost the game!";
            } else {
                finishMessage = "😔 You are the Durak (loser)!";
            }
        } else {
            // Current player won
            if (data.phase === "finished" && gameState.phase === "finished") {
                finishMessage = `🎉 Congratulations! ${loserName} gave up. You won!`;
            } else {
                finishMessage = `🎉 Congratulations! ${loserName} is the Durak. You won!`;
            }
        }
        
        log(finishMessage);
        
        // Show alert with finish message
        alert(finishMessage);
        
        // Update user statistics
        setTimeout(() => {
            loadUserStats();
        }, 500);
        
        // Hide game section after showing final state for a few seconds
        setTimeout(() => {
            document.getElementById("gameSection").style.display = "none";
            log("✅ Game finished. You can search for a new game!");
            // Clear game state
            gameState.gameId = null;
            gameState.finished = false;
            // Reset search button and show it (game is finished)
            updateSearchButton("🔍 Search Game", "#3b82f6", "block");
            document.getElementById("searchStatus").textContent = "Game finished. You can search for a new game!";
        }, 3000); // Hide after 3 seconds
        
        return; // Don't process further UI updates for finished games
    }
    
    // Game is not finished - normal update flow
    if (data.game_id) {
        // Ensure game section is visible when receiving game state (reconnection scenario)
        document.getElementById("gameSection").style.display = "block";
        document.getElementById("gameId").textContent = data.game_id;
        
        // Start timer if not already running (for reconnection scenarios)
        if (!gameTimeInterval && !gameState.finished) {
            startGameTimer();
        }
        
        // Hide active game notice since we're now in the game
        document.getElementById("activeGameNotice").style.display = "none";
        
        // Hide search button since we're in an active game
        updateSearchButton(undefined, undefined, "none");
        
        if (data.current_player !== undefined) {
            log(`👤 Current player: ${data.current_player === playerId ? "You" : (data.current_player || "None")}`);
        }
        
        log(`🎮 Active game loaded: ${data.game_id}`);
    }
    
    // Always render game state
    renderGame();
}

function renderGame() {
    // Update round (just show current round, no limit)
    document.getElementById("round").textContent = 
        `Round ${gameState.round + 1}`;

    // Update deck size
    const deckSizeEl = document.getElementById("deckSize");
    if (gameState.deckSize !== undefined) {
        deckSizeEl.textContent = `${gameState.deckSize} cards`;
    } else {
        deckSizeEl.textContent = "-";
    }

    // Update current player
    const currentPlayerEl = document.getElementById("currentPlayer");
    if (gameState.currentPlayer === playerId) {
        currentPlayerEl.textContent = "You (Your Turn!)";
        currentPlayerEl.style.color = "#10b981";
    } else {
        // Find username for current player
        const currentPlayer = gameState.players.find(p => p.id === gameState.currentPlayer);
        const displayName = currentPlayer ? (currentPlayer.username || gameState.currentPlayer) : gameState.currentPlayer;
        currentPlayerEl.textContent = displayName || "Waiting...";
        currentPlayerEl.style.color = "#f59e0b";
    }

    // Update trump suit
    const trumpSuitEl = document.getElementById("trumpSuit");
    if (gameState.trumpSuit) {
        const suitSymbol = getSuitSymbol(gameState.trumpSuit);
        const suitColor = getSuitColor(gameState.trumpSuit);
        trumpSuitEl.textContent = suitSymbol;
        trumpSuitEl.className = `card-suit ${suitColor}`;
        trumpSuitEl.style.color = suitColor === 'red' ? '#dc2626' : '#1e293b';
    } else {
        trumpSuitEl.textContent = "-";
    }

    // Update phase
    const phaseEl = document.getElementById("gamePhase");
    if (gameState.phase) {
        phaseEl.textContent = gameState.phase;
        // Color code phase
        if (gameState.phase === "attack") {
            phaseEl.style.color = "#3b82f6";
        } else if (gameState.phase === "defend") {
            phaseEl.style.color = "#f59e0b";
        } else if (gameState.phase === "pickup") {
            phaseEl.style.color = "#dc2626";
        }
    } else {
        phaseEl.textContent = "-";
    }

    // Update attacker
    const attackerEl = document.getElementById("attacker");
    if (gameState.attackerId) {
        const attacker = gameState.players.find(p => p.id === gameState.attackerId);
        const attackerName = attacker ? (attacker.username || gameState.attackerId) : gameState.attackerId;
        attackerEl.textContent = gameState.attackerId === playerId ? "You" : attackerName;
        attackerEl.style.color = gameState.attackerId === playerId ? "#10b981" : "#3b82f6";
    } else {
        attackerEl.textContent = "-";
    }

    // Update defender
    const defenderEl = document.getElementById("defender");
    if (gameState.defenderId) {
        const defender = gameState.players.find(p => p.id === gameState.defenderId);
        const defenderName = defender ? (defender.username || gameState.defenderId) : gameState.defenderId;
        defenderEl.textContent = gameState.defenderId === playerId ? "You" : defenderName;
        defenderEl.style.color = gameState.defenderId === playerId ? "#10b981" : "#f59e0b";
    } else {
        defenderEl.textContent = "-";
    }
    
    // Update game time
    updateGameTimeDisplay();

    // Show/hide Pick Up button
    // Defender can pick up cards during defend or pickup phase when there are cards on the board
    const pickUpBtn = document.getElementById("pickUpBtn");
    const pickUpHint = document.getElementById("pickUpHint");
    let isDefender = gameState.defenderId === playerId;
    let hasCommittedCards = gameState.tableCards && Object.keys(gameState.tableCards).length > 0;
    let hasPendingAttacks = gameState.pendingAttacks && gameState.pendingAttacks.length > 0;
    const hasCardsOnBoard = hasCommittedCards || hasPendingAttacks;
    
    if (isDefender && hasCardsOnBoard && !gameState.finished) {
        pickUpBtn.style.display = "inline-block";
        pickUpHint.style.display = "block";
        if (gameState.phase === "pickup") {
            pickUpHint.textContent = "You can't defend. Click 'Pick Up Cards' to take all cards from the board.";
        } else {
            pickUpHint.textContent = "You can pick up all cards from the board instead of defending.";
        }
    } else {
        pickUpBtn.style.display = "none";
        pickUpHint.style.display = "none";
    }

    // Update game status
    const statusEl = document.getElementById("gameStatus");
    const giveUpBtn = document.getElementById("giveUpBtn");
    if (gameState.finished) {
        // In Durak, winner is actually the loser (durak)
        statusEl.textContent = gameState.winner === playerId ? "You Lost (Durak) 😔" : "You Won! 🏆";
        statusEl.style.color = gameState.winner === playerId ? "#dc2626" : "#10b981";
        // Disable give up button when game is finished
        if (giveUpBtn) {
            giveUpBtn.disabled = true;
            giveUpBtn.style.opacity = "0.5";
            giveUpBtn.style.cursor = "not-allowed";
        }
    } else {
        statusEl.textContent = "In Progress";
        statusEl.style.color = "#3b82f6";
        // Enable give up button when game is active
        if (giveUpBtn) {
            giveUpBtn.disabled = false;
            giveUpBtn.style.opacity = "1";
            giveUpBtn.style.cursor = "pointer";
        }
    }


    // Update board: Show both pending attacks and committed cards together
    const tableCardsContainer = document.getElementById("tableCardsContainer");
    const tableCardsEl = document.getElementById("tableCards");
    const endTurnBtn = document.getElementById("endTurnBtn");
    tableCardsEl.innerHTML = "";
    
    const isAttacker = gameState.attackerId === playerId;
    isDefender = gameState.defenderId === playerId;
    const isCurrentPlayer = gameState.currentPlayer === playerId;
    const isMyAttackTurn = gameState.phase === "attack" && isAttacker && isCurrentPlayer;
    const isMyDefendTurn = gameState.phase === "defend" && isDefender && isCurrentPlayer;
    
    // Show pending attacks on the board (selected but not committed)
    hasPendingAttacks = gameState.pendingAttacks && gameState.pendingAttacks.length > 0;
    hasCommittedCards = gameState.tableCards && Object.keys(gameState.tableCards).length > 0;
    
    // Board should be visible if there are pending attacks, committed cards, or if it's defender's turn
    const shouldShowBoard = hasPendingAttacks || hasCommittedCards || isMyDefendTurn;
    
    // Always show board if there are pending attacks, committed cards, or if it's defender's turn
    if (shouldShowBoard) {
        tableCardsContainer.style.display = "block";
        if (isMyDefendTurn && hasCommittedCards) {
            log(`🛡️ Defender turn: Showing ${Object.keys(gameState.tableCards).length} attack card(s) on board`);
        }
        
        // Show pending attacks first (if any) - these are selected by attacker but not yet committed
        if (hasPendingAttacks) {
            log(`📋 Displaying ${gameState.pendingAttacks.length} pending attack card(s) on board`);
            const pendingSection = document.createElement("div");
            pendingSection.style.marginBottom = "20px";
            pendingSection.style.padding = "15px";
            pendingSection.style.background = "#1e293b";
            pendingSection.style.borderRadius = "8px";
            pendingSection.style.border = "2px dashed #3b82f6";
            pendingSection.style.boxShadow = "0 0 10px rgba(59, 130, 246, 0.3)";
            
            const pendingLabel = document.createElement("div");
            pendingLabel.textContent = "🎯 Selected Cards (Click 'End Turn' to commit)";
            pendingLabel.style.color = "#3b82f6";
            pendingLabel.style.fontWeight = "bold";
            pendingLabel.style.marginBottom = "12px";
            pendingLabel.style.fontSize = "15px";
            pendingSection.appendChild(pendingLabel);
            
            const pendingCardsContainer = document.createElement("div");
            pendingCardsContainer.style.display = "flex";
            pendingCardsContainer.style.flexWrap = "wrap";
            pendingCardsContainer.style.gap = "12px";
            pendingCardsContainer.style.justifyContent = "center";
            
            gameState.pendingAttacks.forEach(card => {
                const cardEl = createCardElement(card, gameState.trumpSuit);
                cardEl.style.width = "70px";
                cardEl.style.height = "95px";
                cardEl.style.padding = "8px 6px";
                cardEl.style.cursor = "default";
                cardEl.style.pointerEvents = "none";
                cardEl.style.opacity = "1";
                cardEl.style.border = "2px solid #3b82f6";
                cardEl.style.boxShadow = "0 0 8px rgba(59, 130, 246, 0.5)";
                cardEl.style.transform = "scale(1.05)";
                pendingCardsContainer.appendChild(cardEl);
            });
            
            pendingSection.appendChild(pendingCardsContainer);
            tableCardsEl.appendChild(pendingSection);
        }
        
        // Show committed cards on board (attack/defend pairs)
        if (hasCommittedCards) {
            const committedSection = document.createElement("div");
            committedSection.style.marginTop = hasPendingAttacks ? "20px" : "0";
            committedSection.style.padding = "10px";
            committedSection.style.background = "#1e293b";
            committedSection.style.borderRadius = "8px";
            committedSection.style.border = "2px solid #10b981";
            
            const committedLabel = document.createElement("div");
            if (isMyDefendTurn) {
                committedLabel.textContent = "🛡️ Attack Cards - Select cards to defend";
                committedLabel.style.color = "#f59e0b";
            } else {
                committedLabel.textContent = "🎴 Cards on Board";
                committedLabel.style.color = "#10b981";
            }
            committedLabel.style.fontWeight = "bold";
            committedLabel.style.marginBottom = "12px";
            committedLabel.style.fontSize = "15px";
            committedSection.appendChild(committedLabel);
            
            const committedCardsContainer = document.createElement("div");
            
            Object.entries(gameState.tableCards).forEach(([attackCard, defendCard]) => {
            const pairWrapper = document.createElement("div");
            pairWrapper.className = "table-card-pair";
            pairWrapper.style.display = "flex";
            pairWrapper.style.alignItems = "center";
            pairWrapper.style.marginBottom = "15px";
            pairWrapper.style.gap = "10px";
            
            // Attack card
            const attackWrapper = document.createElement("div");
            attackWrapper.className = "table-card-wrapper";
            const attackLabel = document.createElement("div");
            attackLabel.className = "table-card-label";
            attackLabel.textContent = "Attack";
            attackLabel.style.color = "#3b82f6";
            attackLabel.style.fontWeight = "bold";
            
            const attackCardEl = createCardElement(attackCard, gameState.trumpSuit);
            attackCardEl.style.width = "60px";
            attackCardEl.style.height = "85px";
            attackCardEl.style.padding = "6px 5px";
            attackCardEl.style.cursor = "default";
            attackCardEl.style.pointerEvents = "none";
            
            const attackValueEl = attackCardEl.querySelector(".card-value");
            const attackSuitEl = attackCardEl.querySelector(".card-suit");
            if (attackValueEl) attackValueEl.style.fontSize = "16px";
            if (attackSuitEl) attackSuitEl.style.fontSize = "20px";
            
            attackWrapper.appendChild(attackLabel);
            attackWrapper.appendChild(attackCardEl);
            
            // Arrow
            const arrow = document.createElement("div");
            arrow.textContent = "→";
            arrow.style.fontSize = "24px";
            arrow.style.color = "#94a3b8";
            
            // Defend card (or placeholder)
            const defendWrapper = document.createElement("div");
            defendWrapper.className = "table-card-wrapper";
            const defendLabel = document.createElement("div");
            defendLabel.className = "table-card-label";
            defendLabel.textContent = defendCard ? "Defend" : "?";
            defendLabel.style.color = defendCard ? "#10b981" : "#f59e0b";
            defendLabel.style.fontWeight = "bold";
            
            if (defendCard) {
                const defendCardEl = createCardElement(defendCard, gameState.trumpSuit);
                defendCardEl.style.width = "60px";
                defendCardEl.style.height = "85px";
                defendCardEl.style.padding = "6px 5px";
                defendCardEl.style.cursor = "default";
                defendCardEl.style.pointerEvents = "none";
                
                const defendValueEl = defendCardEl.querySelector(".card-value");
                const defendSuitEl = defendCardEl.querySelector(".card-suit");
                if (defendValueEl) defendValueEl.style.fontSize = "16px";
                if (defendSuitEl) defendSuitEl.style.fontSize = "20px";
                
                defendWrapper.appendChild(defendLabel);
                defendWrapper.appendChild(defendCardEl);
            } else {
                const placeholder = document.createElement("div");
                placeholder.style.width = "60px";
                placeholder.style.height = "85px";
                placeholder.style.border = "2px dashed #f59e0b";
                placeholder.style.borderRadius = "8px";
                placeholder.style.display = "flex";
                placeholder.style.alignItems = "center";
                placeholder.style.justifyContent = "center";
                placeholder.style.color = "#f59e0b";
                placeholder.style.fontSize = "24px";
                placeholder.textContent = "?";
                defendWrapper.appendChild(defendLabel);
                defendWrapper.appendChild(placeholder);
            }
            
            pairWrapper.appendChild(attackWrapper);
            pairWrapper.appendChild(arrow);
            pairWrapper.appendChild(defendWrapper);
            committedCardsContainer.appendChild(pairWrapper);
            });
            
            committedSection.appendChild(committedCardsContainer);
            tableCardsEl.appendChild(committedSection);
        }
        
        // Show End Turn button if attacker has pending cards (always at the bottom of board)
        if (isMyAttackTurn && hasPendingAttacks && !gameState.finished) {
            endTurnBtn.style.display = "block";
            endTurnBtn.style.marginTop = "20px";
        } else {
            endTurnBtn.style.display = "none";
        }
        
        // Debug: Log board state
        if (hasPendingAttacks) {
            log(`✅ Board visible with ${gameState.pendingAttacks.length} pending attack(s): ${gameState.pendingAttacks.join(", ")}`);
        }
    } else {
        // No, pending attacks and no committed cards - hide board
        tableCardsContainer.style.display = "none";
        if (endTurnBtn) endTurnBtn.style.display = "none";
    }

    // Update hand
    const handEl = document.getElementById("hand");
    handEl.innerHTML = "";
    
    if (gameState.hand.length === 0) {
        handEl.innerHTML = "<div style='color: #94a3b8;'>No cards</div>";
    } else {
        const isAttacker = gameState.attackerId === playerId;
        const isDefender = gameState.defenderId === playerId;
        const isCurrentPlayer = gameState.currentPlayer === playerId;
        const isMyAttackTurn = gameState.phase === "attack" && isAttacker && isCurrentPlayer;
        const isMyDefendTurn = gameState.phase === "defend" && isDefender && isCurrentPlayer;
        
        gameState.hand.forEach(card => {
            const cardDiv = createCardElement(card, gameState.trumpSuit);
            
            // Check if card can be selected based on attack rules
            let canSelect = false;
            if (isMyAttackTurn) {
                // Attacker can select only cards with the same value (rank) as existing attack cards
                const allAttackCards = [
                    ...(gameState.pendingAttacks || []),
                    ...Object.keys(gameState.tableCards || {})
                ];
                
                if (allAttackCards.length === 0) {
                    // First card can always be selected
                    canSelect = true;
                } else {
                    // Check if card matches value (rank) of any existing attack card
                    const cardValue = parseCard(card).value;
                    
                    canSelect = allAttackCards.some(attackCard => {
                        const attackValue = parseCard(attackCard).value;
                        // Same value (rank) - only allowed option
                        return attackValue === cardValue;
                    });
                }
                
                // Don't allow selecting cards already in pending attacks
                if (gameState.pendingAttacks && gameState.pendingAttacks.includes(card)) {
                    canSelect = false;
                    cardDiv.style.opacity = "0.5";
                    cardDiv.style.border = "2px solid #3b82f6";
                }
            } else if (isMyDefendTurn) {
                // Defender can select any card (validation happens on server)
                // But darken cards that cannot beat any attack card
                const undefendedAttackCards = Object.entries(gameState.tableCards || {})
                    .filter(([_, defendCard]) => !defendCard)
                    .map(([attackCard]) => attackCard);
                
                if (undefendedAttackCards.length > 0) {
                    const canBeatAny = canBeatAnyAttackCard(card, undefendedAttackCards, gameState.trumpSuit);
                    if (canBeatAny) {
                        // Card can beat at least one attack card - allow selection
                        canSelect = true;
                    } else {
                        // Card cannot beat any attack card - darken it
                        canSelect = false;
                        cardDiv.style.opacity = "0.3";
                        cardDiv.style.filter = "grayscale(70%)";
                        cardDiv.style.cursor = "not-allowed";
                    }
                } else {
                    // No undefended attack cards - allow selection (shouldn't happen, but handle gracefully)
                    canSelect = true;
                }
            }
            
            if (!canSelect && (isMyAttackTurn || isMyDefendTurn)) {
                if (!cardDiv.style.opacity || cardDiv.style.opacity === "1") {
                    // Only set opacity if not already set (defender cards may have different opacity)
                    cardDiv.style.opacity = "0.5";
                }
                if (!cardDiv.style.cursor || cardDiv.style.cursor !== "not-allowed") {
                    cardDiv.style.cursor = "not-allowed";
                }
            }
            
            if (!isMyAttackTurn && !isMyDefendTurn || gameState.finished) {
                cardDiv.classList.add("disabled");
            }
            
            cardDiv.onclick = () => {
                if ((isMyAttackTurn || isMyDefendTurn) && !gameState.finished && canSelect) {
                    playCard(card);
                } else if (isMyAttackTurn && !canSelect) {
                    alert("You can only select cards with the same value (rank) as existing attack cards");
                } else if (isMyDefendTurn && !canSelect) {
                    alert("This card cannot beat any of the attack cards");
                }
            };
            handEl.appendChild(cardDiv);
        });
    }
}

function playCard(card) {
    if (!socket || socket.readyState !== WebSocket.OPEN) {
        alert("Not connected");
        return;
    }

    // Check if it's player's turn based on phase and current player
    const isAttacker = gameState.attackerId === playerId;
    const isDefender = gameState.defenderId === playerId;
    const isCurrentPlayer = gameState.currentPlayer === playerId;
    const isMyAttackTurn = gameState.phase === "attack" && isAttacker && isCurrentPlayer;
    const isMyDefendTurn = gameState.phase === "defend" && isDefender && isCurrentPlayer;
    
    if (!isMyAttackTurn && !isMyDefendTurn) {
        alert("Not your turn");
        return;
    }

    if (gameState.finished) {
        alert("Game is finished");
        return;
    }

    if (!gameState.hand.includes(card)) {
        alert("You don't have this card");
        return;
    }

    if (isMyAttackTurn) {
        // Attacker: select card to add to pending attacks
        socket.send(JSON.stringify({ type: "play_card", card: card }));
        log(`🃏 Selected card for attack: ${card}`);
        // Optimistically add to pending attacks for immediate UI feedback
        if (!gameState.pendingAttacks) {
            gameState.pendingAttacks = [];
        }
        if (!gameState.pendingAttacks.includes(card)) {
            gameState.pendingAttacks.push(card);
            renderGame(); // Update UI immediately
        }
    } else if (isMyDefendTurn) {
        // Defender: need to specify which attack card to beat
        // Find an undefended attack card
        const undefendedCards = Object.entries(gameState.tableCards)
            .filter(([_, defendCard]) => !defendCard)
            .map(([attackCard]) => attackCard);
        
        if (undefendedCards.length === 0) {
            alert("No attack cards to defend");
            return;
        }
        
        // If only one undefended card, use it; otherwise let user select
        const attackCard = undefendedCards[0]; // For now, use first undefended card
        
        socket.send(JSON.stringify({
            type: "play_card",
            card: card,
            attack_card: attackCard
        }));
        log(`🛡️ Defending ${attackCard} with ${card}`);
    }
}

function endTurn() {
    if (!socket || socket.readyState !== WebSocket.OPEN) {
        alert("Not connected");
        return;
    }

    const isAttacker = gameState.attackerId === playerId;
    const isCurrentPlayer = gameState.currentPlayer === playerId;
    const isMyAttackTurn = gameState.phase === "attack" && isAttacker && isCurrentPlayer;
    
    if (!isMyAttackTurn) {
        alert("You can only end turn when it's your turn to attack");
        return;
    }

    if (!gameState.pendingAttacks || gameState.pendingAttacks.length === 0) {
        alert("No cards selected to attack with");
        return;
    }

    socket.send(JSON.stringify({ type: "end_turn" }));

    log(`✅ Ending turn with ${gameState.pendingAttacks.length} card(s)`);
    
    // Optimistically move pending attacks to table cards for immediate UI feedback
    if (gameState.pendingAttacks && gameState.pendingAttacks.length > 0) {
        if (!gameState.tableCards) {
            gameState.tableCards = {};
        }
        gameState.pendingAttacks.forEach(card => {
            gameState.tableCards[card] = ""; // Empty string means not defended yet
        });
        gameState.pendingAttacks = []; // Clear pending attacks
        gameState.phase = "defend"; // Switch to defend phase
        renderGame(); // Update UI immediately
    }
}

function updateConnectionStatus(connected) {
    const statusEl = document.getElementById("connectionStatus");
    if (connected) {
        statusEl.textContent = "Connected";
        statusEl.className = "status-badge ready";
    } else {
        statusEl.textContent = "Disconnected";
        statusEl.className = "status-badge waiting";
    }
}

// Card utility functions
function parseCard(cardString) {
    // Card format: "AS", "10H", "KD", "2C", etc.
    const suit = cardString.slice(-1); // Last character
    const value = cardString.slice(0, -1); // Everything except last character
    return { value, suit };
}

// CardValueOrder maps card values to their numeric order for comparison (matches backend)
const CardValueOrder = {
    "2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7, "8": 8, "9": 9,
    "10": 10, "J": 11, "Q": 12, "K": 13, "A": 14
};

// canBeat checks if a defending card can beat an attacking card (matches backend logic)
function canBeat(attackingCard, defendingCard, trumpSuit) {
    const attackParsed = parseCard(attackingCard);
    const defendParsed = parseCard(defendingCard);
    
    // Validate cards
    if (!attackParsed.suit || !defendParsed.suit || !attackParsed.value || !defendParsed.value) {
        return false;
    }
    
    // Validate card values exist
    const attackVal = CardValueOrder[attackParsed.value];
    const defendVal = CardValueOrder[defendParsed.value];
    if (attackVal === undefined || defendVal === undefined) {
        return false;
    }
    
    const attackingIsTrump = attackParsed.suit === trumpSuit;
    const defendingIsTrump = defendParsed.suit === trumpSuit;
    
    // Trump beats non-trump
    if (defendingIsTrump && !attackingIsTrump) {
        return true;
    }
    if (!defendingIsTrump && attackingIsTrump) {
        return false;
    }
    
    // Both are trump or both are non-trump
    if (attackingIsTrump && defendingIsTrump) {
        // Both trump: higher value wins (strictly greater)
        return defendVal > attackVal;
    }
    
    // Both non-trump: must be same suit and higher value
    if (attackParsed.suit !== defendParsed.suit) {
        return false;
    }
    
    // Same suit, non-trump: defending card must have strictly higher value
    return defendVal > attackVal;
}

// canBeatAnyAttackCard checks if a card can beat any of the undefended attack cards
function canBeatAnyAttackCard(card, undefendedAttackCards, trumpSuit) {
    if (!undefendedAttackCards || undefendedAttackCards.length === 0) {
        return false;
    }
    
    return undefendedAttackCards.some(attackCard => {
        return canBeat(attackCard, card, trumpSuit);
    });
}

function getSuitSymbol(suit) {
    const suits = {
        'S': '♠', // Spades
        'H': '♥', // Hearts
        'D': '♦', // Diamonds
        'C': '♣'  // Clubs
    };
    return suits[suit] || suit;
}

function getSuitColor(suit) {
    return (suit === 'H' || suit === 'D') ? 'red' : 'black';
}

function formatCardValue(value) {
    // Format card values for display
    const valueMap = {
        'A': 'A',
        'J': 'J',
        'Q': 'Q',
        'K': 'K'
    };
    return valueMap[value] || value;
}

function createCardElement(cardString, trumpSuit = null) {
    const { value, suit } = parseCard(cardString);
    const suitSymbol = getSuitSymbol(suit);
    const suitColor = getSuitColor(suit);
    const displayValue = formatCardValue(value);
    const isTrump = trumpSuit && suit === trumpSuit;

    const cardDiv = document.createElement("div");
    cardDiv.className = `card ${suitColor}`;
    if (isTrump) {
        cardDiv.classList.add("trump");
    }
    cardDiv.setAttribute("data-card", cardString);

    const valueEl = document.createElement("div");
    valueEl.className = "card-value";
    valueEl.textContent = displayValue;

    const suitEl = document.createElement("div");
    suitEl.className = "card-suit";
    suitEl.textContent = suitSymbol;

    cardDiv.appendChild(valueEl);
    cardDiv.appendChild(suitEl);

    // Add trump indicator
    if (isTrump) {
        const trumpBadge = document.createElement("div");
        trumpBadge.textContent = "★";
        trumpBadge.style.position = "absolute";
        trumpBadge.style.top = "2px";
        trumpBadge.style.right = "4px";
        trumpBadge.style.fontSize = "12px";
        trumpBadge.style.color = "#fbbf24";
        cardDiv.appendChild(trumpBadge);
    }

    return cardDiv;
}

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
    restoreSession();
});

// Handle page visibility change (user comes back to tab)
document.addEventListener("visibilitychange", () => {
    if (!document.hidden && authToken && socket) {
        // Page became visible again, check connection
        if (socket.readyState === WebSocket.CLOSED || socket.readyState === WebSocket.CLOSING) {
            log("🔄 Connection lost, attempting to reconnect...");
            if (gameState.gameId) {
                // Try to reconnect to active game
                startConnectWebSocket();
            }
        } else if (socket.readyState === WebSocket.OPEN && gameState.gameId) {
            // Connection is open, refresh game state
            socket.send(JSON.stringify({ type: "get_game_state", game_id: gameState.gameId }));
        }
    }
});
