// The state of the client. It is changed only by setState and setGame, and the screen follows it: see ./view.

import type { CardCode, GamePlayer } from "../gameTypes";
import type { KindRating, RematchStatus } from "../wsproto/messages.gen";
import { type DurakState, emptyDurakState } from "./games/durak/state";
import { emptyPokerState, type PokerState } from "./games/poker/state";
import { emptyTwentyOneState, type TwentyOneState } from "./games/twentyone/state";
import { emptyUnoState, type UnoState } from "./games/uno/state";

/** What all games have, and the part of each kind of game. */
export interface GameStateShape {
  /** The table is on the screen. Otherwise `gameId` is a game that the player can return to */
  open: boolean;
  /** The game of other players: the player only looks on */
  watching: boolean;
  gameId: string | null;
  /** The kind of the game, as in the messages of the lobby */
  kind: string;
  hand: CardCode[];
  currentPlayer: string | null;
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
  durak: DurakState;
  twentyOne: TwentyOneState;
  uno: UnoState;
  poker: PokerState;
}

export interface AppStateShape {
  socket: WebSocket | null;
  /** The socket changes its own `readyState` silently, so the connection is noted here */
  connected: boolean;
  sessionExpired: boolean;
  /** The player has opened the game in another tab. This one does not connect until they ask for it */
  otherTab: boolean;
  gameState: GameStateShape;
  playerId: string;
  username: string;
  /** Plays without an account */
  guest: boolean;
  authToken: string;
  /** The player's results in the games that they have finished; null until the server has told them */
  ratings: KindRating[] | null;
  /** The kind of game that the player wants to play next */
  chosenKind: string;
  /** The lobby shows the page of the chosen game, not the list of games */
  gamePage: boolean;
  isSearchingForGame: boolean;
  /** The server has been asked for a game that begins at once */
  startingGame: boolean;
  /** The player has opened the page or signed in, and the server has not told yet whether they have a game */
  entering: boolean;
  /** The player waits for a friend: as the host, who sends the link, or as the one who has opened it */
  invite: { code: string; host: boolean; kind: string } | null;
  /** The code of a link that the server has not been asked about or has not answered yet */
  openedInvite: string;
  /** Another game with the last opponent: offered by the player or by the opponent, impossible, or not accepted in time */
  rematch: RematchStatus | null;
  /** A game with the bot: offered in this search, or refused until the next one */
  botOffer: "offered" | "declined" | null;
  /** How many players look for each kind of game, as the server last reported; null if it has not yet */
  lobby: { searching: Record<string, number> } | null;
}

export function emptyGameState(): GameStateShape {
  return {
    open: false,
    watching: false,
    gameId: null,
    kind: "durak",
    hand: [],
    currentPlayer: null,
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
    durak: emptyDurakState(),
    twentyOne: emptyTwentyOneState(),
    uno: emptyUnoState(),
    poker: emptyPokerState(),
  };
}

function emptyState(): AppStateShape {
  return {
    socket: null,
    connected: false,
    sessionExpired: false,
    otherTab: false,
    gameState: emptyGameState(),
    playerId: "",
    username: "",
    guest: false,
    authToken: "",
    ratings: null,
    chosenKind: "durak",
    gamePage: false,
    isSearchingForGame: false,
    startingGame: false,
    entering: false,
    invite: null,
    openedInvite: "",
    rematch: null,
    botOffer: null,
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

/** The player's results in one kind of game. Everybody starts with the same rating. */
export function statsIn(kind: string): Omit<KindRating, "kind"> {
  return current.ratings?.find((r) => r.kind === kind) ?? { rating: 1500, wins: 0, losses: 0 };
}

/** Whose place is at the bottom of the screen: the player, or one of those who are watched. */
export function bottomPlayerId({ playerId, gameState }: ReadonlyState): string {
  return gameState.watching ? (gameState.players[0]?.id ?? "") : playerId;
}

export type Screen = "auth" | "otherTab" | "lobby" | "searching" | "inviting" | "rejoin" | "loading" | "game" | "result";

/** What the player sees. Nothing else decides it. */
export function currentScreen({ playerId, otherTab, gameState, isSearchingForGame, startingGame, entering, invite }: ReadonlyState): Screen {
  if (!playerId) return "auth";
  if (otherTab) return "otherTab";
  // A game without players has been announced, but its cards are on the way
  if (startingGame || (gameState.open && !gameState.finished && gameState.players.length === 0)) return "loading";
  if (gameState.open) return gameState.finished ? "result" : "game";
  if (entering) return "loading";
  if (gameState.gameId) return "rejoin";
  if (invite) return "inviting";
  return isSearchingForGame ? "searching" : "lobby";
}

/** Another one after every load of the page. */
const TAB_ID = `${Date.now()}-${Math.random()}`;

/** Stays after a logout. */
const ACCOUNT_KEY = "cardsgo_account";

/**
 * Remembers who is signed in, not how: the access token is kept in memory only, so that a script injected
 * into the page finds nothing in the storage. After a reload the refresh cookie is exchanged for a new one.
 */
export const session = {
  save(): void {
    if (state.playerId && state.username) {
      localStorage.setItem("playerId", state.playerId);
      localStorage.setItem("username", state.username);
      if (state.guest) {
        localStorage.setItem("guest", "1");
      } else {
        localStorage.removeItem("guest");
        localStorage.setItem(ACCOUNT_KEY, "1");
      }
    }
  },

  load(): boolean {
    const playerId = localStorage.getItem("playerId");
    const username = localStorage.getItem("username");
    if (!playerId || !username) return false;
    setState({ playerId, username, guest: localStorage.getItem("guest") !== null });
    return true;
  },

  /** Whether somebody has signed in to an account in this browser: they need the form for that first. */
  hadAccount(): boolean {
    return localStorage.getItem(ACCOUNT_KEY) !== null;
  },

  /** This tab plays from now on: the one that the player has opened last. */
  claimTab(): void {
    localStorage.setItem("activeTab", TAB_ID);
  },

  /** Whether somebody has opened the game or signed in in another tab since then. */
  claimedByOtherTab(): boolean {
    const tab = localStorage.getItem("activeTab");
    return !!tab && tab !== TAB_ID;
  },

  /**
   * The same, but only for this player. The server tells about it only those who are connected, not a tab
   * that has lost its connection or sleeps in the background of a phone.
   */
  inOtherTab(): boolean {
    return session.claimedByOtherTab() && localStorage.getItem("playerId") === state.playerId;
  },

  clear(): void {
    for (const key of ["playerId", "username", "guest", "activeTab"]) localStorage.removeItem(key);
  },
};
