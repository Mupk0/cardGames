// State management module with observers/listeners

import type { CardCode, GamePlayer, LastDefendedPair, TableCards } from "../gameTypes";

export interface GameStateShape {
  gameId: string | null;
  hand: CardCode[];
  round: number;
  deckSize: number;
  /** Cards out of the game */
  discardSize: number;
  currentPlayer: string | null;
  attackerId: string | null;
  defenderId: string | null;
  phase: string;
  trumpCard: string | null;
  trumpSuit: string | null;
  tableCards: TableCards;
  pendingAttacks: CardCode[];
  pendingAttacksCount: number;
  players: GamePlayer[];
  finished: boolean;
  winner: string | null;
  elapsedTime: number;
  gameStartTime: number | null;
  turnElapsedTime: number;
  /** Seconds a player has for a turn; set by the server. */
  turnTimeout: number;
  /** Turns this player has missed in a row, and how many lose the game */
  missedTurns: number;
  maxMissedTurns: number;
  lastTurnElapsedTime: number;
  lastTurnElapsedTimeUpdate: number | null;
  showBeatenCards: boolean;
  beatenCardsSnapshot: TableCards | null;
  lastDefendedPair: LastDefendedPair | null;
}

export interface AppStateShape {
  socket: WebSocket | null;
  sessionExpired: boolean;
  gameState: GameStateShape;
  gameTimeInterval: ReturnType<typeof setInterval> | null;
  playerId: string;
  username: string;
  authToken: string;
  isSearchingForGame: boolean;
}

export type StateChangeListener = (
  newValue: unknown,
  oldValue: unknown,
  path: string
) => void;

interface StoredListener {
  id: number;
  callback: StateChangeListener;
}

function emptyGameState(): GameStateShape {
  return {
    gameId: null,
    hand: [],
    round: 0,
    deckSize: 0,
    discardSize: 0,
    currentPlayer: null,
    attackerId: null,
    defenderId: null,
    phase: "attack",
    trumpCard: null,
    trumpSuit: null,
    tableCards: {},
    pendingAttacks: [],
    pendingAttacksCount: 0,
    players: [],
    finished: false,
    winner: null,
    elapsedTime: 0,
    gameStartTime: null,
    turnElapsedTime: 0,
    turnTimeout: 30,
    missedTurns: 0,
    maxMissedTurns: 0,
    lastTurnElapsedTime: 0,
    lastTurnElapsedTimeUpdate: null,
    showBeatenCards: false,
    beatenCardsSnapshot: null,
    lastDefendedPair: null,
  };
}

const _state: AppStateShape = {
  socket: null,
  sessionExpired: false,
  gameState: emptyGameState(),
  gameTimeInterval: null,
  playerId: "",
  username: "",
  authToken: "",
  isSearchingForGame: false,
};

const listeners = new Map<string, Set<StoredListener>>();
const globalListeners = new Set<StoredListener>();
let listenerIdCounter = 0;

function getValueByPath(obj: unknown, path: string): unknown {
  if (!path) return obj;
  if (!obj || typeof obj !== "object") return undefined;
  return path.split(".").reduce((current: unknown, key: string) => {
    if (current == null || typeof current !== "object") return undefined;
    return (current as Record<string, unknown>)[key];
  }, obj);
}

function setValueByPath(
  obj: Record<string, unknown>,
  path: string,
  value: unknown
): void {
  if (!path) {
    Object.assign(obj, value as object);
    return;
  }
  const keys = path.split(".");
  const lastKey = keys.pop()!;
  const target = keys.reduce((current: Record<string, unknown>, key) => {
    const next = current[key];
    if (!next || typeof next !== "object") {
      current[key] = {};
    }
    return current[key] as Record<string, unknown>;
  }, obj);
  target[lastKey] = value;
}

function notifyListeners(path: string, newValue: unknown, oldValue: unknown): void {
  const pathListeners = listeners.get(path);
  if (pathListeners) {
    pathListeners.forEach((listener) => {
      try {
        listener.callback(newValue, oldValue, path);
      } catch (error) {
        console.error(`Error in state listener for path "${path}":`, error);
      }
    });
  }

  const pathParts = path.split(".");
  for (let i = pathParts.length - 1; i > 0; i--) {
    const parentPath = pathParts.slice(0, i).join(".");
    const parentListeners = listeners.get(parentPath);
    if (parentListeners) {
      parentListeners.forEach((listener) => {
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

function notifyGlobalListeners(
  path: string,
  newValue: unknown,
  oldValue: unknown
): void {
  globalListeners.forEach((listener) => {
    try {
      listener.callback(newValue, oldValue, path);
    } catch (error) {
      console.error("Error in global state listener:", error);
    }
  });
}

function createProxy<T extends object>(target: T, basePath = ""): T {
  return new Proxy(target, {
    set(obj, prop, value) {
      const key = String(prop);
      const oldValue = (obj as Record<string, unknown>)[key];
      const path = basePath ? `${basePath}.${key}` : key;

      let next = value;
      if (
        value &&
        typeof value === "object" &&
        !Array.isArray(value) &&
        !(value instanceof Date) &&
        !(value instanceof WebSocket)
      ) {
        next = createProxy(value as object, path) as typeof value;
      }

      (obj as Record<string, unknown>)[key] = next as unknown;
      notifyListeners(path, next, oldValue);
      notifyGlobalListeners(path, next, oldValue);
      return true;
    },

    get(obj, prop) {
      if (prop === "__isProxy" || prop === "__target") {
        return undefined;
      }
      if (!obj || typeof obj !== "object") {
        return undefined;
      }
      const key = String(prop);
      const value = (obj as Record<string, unknown>)[key];
      if (value == null) {
        return value;
      }
      if (
        typeof value === "object" &&
        !Array.isArray(value) &&
        !(value instanceof Date) &&
        !(value instanceof WebSocket) &&
        key !== "constructor"
      ) {
        const path = basePath ? `${basePath}.${key}` : key;
        return createProxy(value as object, path);
      }
      return value;
    },
  });
}

const proxiedState = createProxy(_state);

/** Reactive root state (proxied). */
export const state = proxiedState as AppStateShape;

export const stateManager = {
  subscribe(pathOrCallback: string | StateChangeListener, callback?: StateChangeListener): number {
    const listenerId = ++listenerIdCounter;

    if (typeof pathOrCallback === "function") {
      globalListeners.add({ id: listenerId, callback: pathOrCallback });
      return listenerId;
    }

    const path = pathOrCallback;
    if (!listeners.has(path)) {
      listeners.set(path, new Set());
    }
    listeners.get(path)!.add({ id: listenerId, callback: callback! });
    return listenerId;
  },

  unsubscribe(listenerId: number): void {
    for (const listener of globalListeners) {
      if (listener.id === listenerId) {
        globalListeners.delete(listener);
        return;
      }
    }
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

  get(path?: string): unknown {
    if (!path) {
      return JSON.parse(JSON.stringify(_state));
    }
    return getValueByPath(_state, path);
  },

  set(path: string, value: unknown): void {
    setValueByPath(_state as unknown as Record<string, unknown>, path, value);
    const currentValue = getValueByPath(_state, path);
    notifyListeners(path, currentValue, currentValue);
    notifyGlobalListeners(path, currentValue, currentValue);
  },

  reset(): void {
    const oldState = JSON.parse(JSON.stringify(_state)) as AppStateShape;

    _state.socket = null;
    _state.sessionExpired = false;
    _state.gameState = emptyGameState();
    _state.gameTimeInterval = null;
    _state.playerId = "";
    _state.username = "";
    _state.authToken = "";
    _state.isSearchingForGame = false;

    notifyGlobalListeners("*", _state, oldState);
  },
};

/**
 * Remembers who is signed in, not how: the access token is kept in memory only, so that a script injected
 * into the page finds nothing in the storage. After a reload the refresh cookie is exchanged for a new one.
 */
export const session = {
  save(): void {
    if (state.playerId && state.username) {
      localStorage.setItem("playerId", state.playerId);
      localStorage.setItem("username", state.username);
      if (state.gameState.gameId) {
        localStorage.setItem("gameId", state.gameState.gameId);
      }
    }
  },

  load(): boolean {
    localStorage.removeItem("authToken"); // saved by earlier versions
    const pid = localStorage.getItem("playerId");
    const uname = localStorage.getItem("username");
    const gid = localStorage.getItem("gameId");

    if (pid && uname) {
      state.playerId = pid;
      state.username = uname;
      if (gid) {
        state.gameState.gameId = gid;
      }
      return true;
    }
    return false;
  },

  clear(): void {
    localStorage.removeItem("authToken");
    localStorage.removeItem("playerId");
    localStorage.removeItem("username");
    localStorage.removeItem("refreshToken");
    localStorage.removeItem("gameId");
  },

  clearGame(): void {
    localStorage.removeItem("gameId");
    state.gameState.gameId = null;
    state.gameState.gameStartTime = null;
    state.gameState.elapsedTime = 0;
    state.gameState.turnElapsedTime = 0;
    state.gameState.lastTurnElapsedTime = 0;
    state.gameState.lastTurnElapsedTimeUpdate = null;
  },
};
