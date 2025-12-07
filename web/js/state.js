// State management module with observers/listeners
// Manages application state including game state, auth state, and session
// Provides reactive state updates through observers

/**
 * State change listener function type
 * @callback StateChangeListener
 * @param {any} newValue - The new value
 * @param {any} oldValue - The previous value
 * @param {string} path - The path to the changed property (e.g., 'gameState.currentPlayer')
 */

// Internal state object
const _state = {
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

// Listener storage: Map<path, Set<listeners>>
const listeners = new Map();
// Global listeners (listen to all changes)
const globalListeners = new Set();

// Listener ID counter
let listenerIdCounter = 0;

/**
 * Gets a nested property value by path
 * @param {object} obj - The object to traverse
 * @param {string} path - Dot-separated path (e.g., 'gameState.currentPlayer')
 * @returns {any} The value at the path
 */
function getValueByPath(obj, path) {
    if (!path) return obj;
    if (!obj) return undefined;
    return path.split('.').reduce((current, key) => {
        if (current == null) return undefined;
        return current[key];
    }, obj);
}

/**
 * Sets a nested property value by path
 * @param {object} obj - The object to modify
 * @param {string} path - Dot-separated path
 * @param {any} value - The value to set
 */
function setValueByPath(obj, path, value) {
    if (!path) {
        Object.assign(obj, value);
        return;
    }
    const keys = path.split('.');
    const lastKey = keys.pop();
    const target = keys.reduce((current, key) => {
        if (!current[key] || typeof current[key] !== 'object') {
            current[key] = {};
        }
        return current[key];
    }, obj);
    target[lastKey] = value;
}

/**
 * Creates a deep proxy for reactive state updates
 * @param {object} target - The object to proxy
 * @param {string} basePath - Base path for this object
 * @returns {Proxy} Proxied object
 */
function createProxy(target, basePath = '') {
    return new Proxy(target, {
        set(obj, prop, value) {
            const oldValue = obj[prop];
            const path = basePath ? `${basePath}.${prop}` : prop;
            
            // If value is an object, create a proxy for it
            if (value && typeof value === 'object' && !Array.isArray(value) && !(value instanceof Date) && !(value instanceof WebSocket)) {
                value = createProxy(value, path);
            }
            
            // Set the value
            obj[prop] = value;
            
            // Notify listeners
            notifyListeners(path, value, oldValue);
            
            // Notify global listeners
            notifyGlobalListeners(path, value, oldValue);
            
            return true;
        },
        
        get(obj, prop) {
            // Handle special properties
            if (prop === '__isProxy' || prop === '__target') {
                return undefined;
            }
            
            // Ensure obj exists
            if (!obj || typeof obj !== 'object') {
                return undefined;
            }
            
            const value = obj[prop];
            
            // Return undefined if value is null or undefined
            if (value == null) {
                return value;
            }
            
            // Return proxy for nested objects
            if (typeof value === 'object' && !Array.isArray(value) && !(value instanceof Date) && !(value instanceof WebSocket) && prop !== 'constructor') {
                const path = basePath ? `${basePath}.${prop}` : prop;
                return createProxy(value, path);
            }
            
            return value;
        }
    });
}

/**
 * Notifies listeners for a specific path
 * @param {string} path - The path that changed
 * @param {any} newValue - The new value
 * @param {any} oldValue - The old value
 */
function notifyListeners(path, newValue, oldValue) {
    // Notify exact path listeners
    const pathListeners = listeners.get(path);
    if (pathListeners) {
        pathListeners.forEach(listener => {
            try {
                listener.callback(newValue, oldValue, path);
            } catch (error) {
                console.error(`Error in state listener for path "${path}":`, error);
            }
        });
    }
    
    // Notify parent path listeners (e.g., 'gameState' listeners should be notified for 'gameState.currentPlayer')
    const pathParts = path.split('.');
    for (let i = pathParts.length - 1; i > 0; i--) {
        const parentPath = pathParts.slice(0, i).join('.');
        const parentListeners = listeners.get(parentPath);
        if (parentListeners) {
            parentListeners.forEach(listener => {
                try {
                    const parentValue = getValueByPath(_state, parentPath);
                    listener.callback(parentValue, parentValue, parentPath);
                } catch (error) {
                    console.error(`Error in state listener for path "${parentPath}":`, error);
                }
            });
        }
    }
}

/**
 * Notifies global listeners
 * @param {string} path - The path that changed
 * @param {any} newValue - The new value
 * @param {any} oldValue - The old value
 */
function notifyGlobalListeners(path, newValue, oldValue) {
    globalListeners.forEach(listener => {
        try {
            listener.callback(newValue, oldValue, path);
        } catch (error) {
            console.error(`Error in global state listener:`, error);
        }
    });
}

// Create proxied state - ensure it's created immediately
const proxiedState = createProxy(_state);

// Export the proxied state
export const state = proxiedState;

/**
 * State manager API
 */
export const stateManager = {
    /**
     * Subscribe to state changes
     * @param {string|StateChangeListener} pathOrCallback - Path to watch (e.g., 'gameState.currentPlayer') or callback for all changes
     * @param {StateChangeListener} [callback] - Callback function (required if first param is a path)
     * @returns {number} Listener ID for unsubscribing
     */
    subscribe(pathOrCallback, callback) {
        const listenerId = ++listenerIdCounter;
        
        // If first argument is a function, it's a global listener
        if (typeof pathOrCallback === 'function') {
            globalListeners.add({
                id: listenerId,
                callback: pathOrCallback
            });
            return listenerId;
        }
        
        // Otherwise, it's a path-specific listener
        const path = pathOrCallback;
        if (!listeners.has(path)) {
            listeners.set(path, new Set());
        }
        
        listeners.get(path).add({
            id: listenerId,
            callback: callback
        });
        
        return listenerId;
    },
    
    /**
     * Unsubscribe from state changes
     * @param {number} listenerId - The listener ID returned from subscribe
     */
    unsubscribe(listenerId) {
        // Remove from global listeners
        for (const listener of globalListeners) {
            if (listener.id === listenerId) {
                globalListeners.delete(listener);
                return;
            }
        }
        
        // Remove from path-specific listeners
        for (const [path, pathListeners] of listeners.entries()) {
            for (const listener of pathListeners) {
                if (listener.id === listenerId) {
                    pathListeners.delete(listener);
                    if (pathListeners.size === 0) {
                        listeners.delete(path);
                    }
                    return;
                }
            }
        }
    },
    
    /**
     * Get current state value by path
     * @param {string} [path] - Dot-separated path (e.g., 'gameState.currentPlayer'). If omitted, returns entire state
     * @returns {any} The value at the path
     */
    get(path) {
        if (!path) {
            return JSON.parse(JSON.stringify(_state)); // Return deep copy
        }
        return getValueByPath(_state, path);
    },
    
    /**
     * Update state value by path
     * @param {string} path - Dot-separated path (e.g., 'gameState.currentPlayer')
     * @param {any} value - The value to set
     */
    set(path, value) {
        setValueByPath(_state, path, value);
        // The proxy will handle notifications
        const currentValue = getValueByPath(_state, path);
        notifyListeners(path, currentValue, currentValue);
        notifyGlobalListeners(path, currentValue, currentValue);
    },
    
    /**
     * Batch update multiple state values
     * @param {object} updates - Object with path-value pairs or nested updates
     * @example
     * stateManager.batchUpdate({
     *   'gameState.currentPlayer': 'player123',
     *   'gameState.phase': 'defend'
     * });
     */
    batchUpdate(updates) {
        // Collect all changes first
        const changes = [];
        
        for (const [path, value] of Object.entries(updates)) {
            const oldValue = getValueByPath(_state, path);
            setValueByPath(_state, path, value);
            changes.push({ path, newValue: value, oldValue });
        }
        
        // Notify all changes
        changes.forEach(({ path, newValue, oldValue }) => {
            notifyListeners(path, newValue, oldValue);
            notifyGlobalListeners(path, newValue, oldValue);
        });
    },
    
    /**
     * Reset state to initial values
     */
    reset() {
        const oldState = JSON.parse(JSON.stringify(_state));
        
        _state.socket = null;
        _state.sessionExpired = false;
        _state.gameState = {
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
        };
        _state.gameTimeInterval = null;
        _state.playerId = '';
        _state.username = '';
        _state.authToken = '';
        
        // Notify all listeners
        notifyGlobalListeners('*', _state, oldState);
    },
    
    /**
     * Get listener count for debugging
     * @returns {object} Statistics about listeners
     */
    getListenerStats() {
        const pathCounts = {};
        for (const [path, pathListeners] of listeners.entries()) {
            pathCounts[path] = pathListeners.size;
        }
        return {
            global: globalListeners.size,
            paths: pathCounts,
            total: globalListeners.size + Array.from(listeners.values()).reduce((sum, set) => sum + set.size, 0)
        };
    }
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
