// The state of the client. It is changed only by setState and setGame, and the screen follows it: see ./view.

import type { CardCode, GamePlayer, LastDefendedPair, TableCards } from "../gameTypes";
import type { RematchStatus } from "../wsproto/messages.gen";

export interface GameStateShape {
  /** The table is on the screen. Otherwise `gameId` is a game that the player can return to */
  open: boolean;
  /** The game of other players: the player only looks on */
  watching: boolean;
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
  /** The socket changes its own `readyState` silently, so the connection is noted here */
  connected: boolean;
  sessionExpired: boolean;
  gameState: GameStateShape;
  playerId: string;
  username: string;
  /** The server is not in production */
  testEnvironment: boolean;
  authToken: string;
  isSearchingForGame: boolean;
  /** The player waits for a friend: as the host, who sends the link, or as the one who has opened it */
  invite: { code: string; host: boolean } | null;
  /** The code of a link that the server has not been asked about or has not answered yet */
  openedInvite: string;
  /** Another game with the last opponent: offered by the player or by the opponent, impossible, or not accepted in time */
  rematch: RematchStatus | null;
  /** Players in the lobby, as the server last reported; null if it has not yet */
  lobby: { online: number; searching: number } | null;
}

export function emptyGameState(): GameStateShape {
  return {
    open: false,
    watching: false,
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

function emptyState(): AppStateShape {
  return {
    socket: null,
    connected: false,
    sessionExpired: false,
    gameState: emptyGameState(),
    playerId: "",
    username: "",
    testEnvironment: false,
    authToken: "",
    isSearchingForGame: false,
    invite: null,
    openedInvite: "",
    rematch: null,
    lobby: null,
  };
}

const current = emptyState();

type ReadonlyState = Readonly<Omit<AppStateShape, "gameState">> & { readonly gameState: Readonly<GameStateShape> };

export const state: ReadonlyState = current;

const listeners = new Set<() => void>();
let depth = 0;
let changed = false;

/** Calls the listener after every change. Returns a function that stops it. */
export function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** Several changes at once: the listeners are called when all of them are done, and never see a half of them. */
export function batch(change: () => void): void {
  depth++;
  try {
    change();
  } finally {
    depth--;
    if (depth === 0 && changed) {
      changed = false;
      listeners.forEach((listener) => listener());
    }
  }
}

export function setState(change: Partial<AppStateShape>): void {
  batch(() => {
    Object.assign(current, change);
    changed = true;
  });
}

export function setGame(change: Partial<GameStateShape>): void {
  setState({ gameState: { ...current.gameState, ...change } });
}

/** For tests. */
export function resetState(): void {
  setState(emptyState());
}

/** Whose place is at the bottom of the screen: the player, or one of those who are watched. */
export function bottomPlayerId({ playerId, gameState }: ReadonlyState): string {
  return gameState.watching ? (gameState.players[0]?.id ?? "") : playerId;
}

export type Screen = "auth" | "lobby" | "searching" | "inviting" | "rejoin" | "game" | "result";

/** What the player sees. Nothing else decides it. */
export function currentScreen({ playerId, gameState, isSearchingForGame, invite }: ReadonlyState): Screen {
  if (!playerId) return "auth";
  if (gameState.open) return gameState.finished ? "result" : "game";
  if (gameState.gameId) return "rejoin";
  if (invite) return "inviting";
  return isSearchingForGame ? "searching" : "lobby";
}

/**
 * Remembers who is signed in, not how: the access token is kept in memory only, so that a script injected
 * into the page finds nothing in the storage. After a reload the refresh cookie is exchanged for a new one.
 */
export const session = {
  save(): void {
    if (state.playerId && state.username) {
      localStorage.setItem("playerId", state.playerId);
      localStorage.setItem("username", state.username);
    }
  },

  load(): boolean {
    const playerId = localStorage.getItem("playerId");
    const username = localStorage.getItem("username");
    if (!playerId || !username) return false;
    setState({ playerId, username });
    return true;
  },

  clear(): void {
    for (const key of ["playerId", "username"]) localStorage.removeItem(key);
  },
};
