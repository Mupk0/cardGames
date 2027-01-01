import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { describeWatched, resultReason } from "./gameUi/gameResult";
import { updateGameState } from "./game";
import type { DurakMessage } from "./games/durak/state";
import { handleActiveGame, handleError, handleNewGame } from "./lobby";
import { bottomPlayerId, currentScreen, resetState, setState, state } from "./state";
import { stopGameTimer } from "./timers";
import { closeWatchList, handleGames, handleWatchState, initWatchList, openWatchedKind, openWatchList, showWatchKinds, stopWatching, watchGame } from "./watch";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showSuccess: vi.fn(), showWarning: vi.fn() }));
vi.mock("./cards", async (original) => ({ ...(await original<object>()), createCardElement: () => ({ setAttribute: () => {} }) }));
vi.mock("./websocket", () => ({ connectWebSocket: vi.fn() }));
vi.mock("./accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));

class FakeWebSocket {
  static OPEN = 1;
  readyState = FakeWebSocket.OPEN;
  send = vi.fn();
}

const WATCH = ['{"type":"watch_game","game_id":"g1"}'];

function connect(): FakeWebSocket {
  const socket = new FakeWebSocket();
  setState({ socket: socket as unknown as WebSocket });
  return socket;
}

const message = (change: DurakMessage = {}): DurakMessage => ({
  game_id: "g1", hand: [], trump_card: "6S", table_cards: {}, deck_size: 24, phase: "attack",
  current_player: "a", attacker_id: "a", defender_id: "b",
  players: [{ id: "a", username: "Ann", hand_size: 6 }, { id: "b", username: "Bob", hand_size: 6 }], ...change,
});

describe("watching a game", () => {
  beforeAll(() => {
    vi.stubGlobal("WebSocket", FakeWebSocket);
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    vi.stubGlobal("document", { hidden: true, getElementById: () => null, querySelector: () => null, querySelectorAll: () => [] });
  });
  afterAll(() => {
    stopGameTimer();
    vi.unstubAllGlobals();
  });
  beforeEach(() => {
    stopWatching();
    resetState();
    setState({ playerId: "me" });
  });

  it("shows the chosen game and no other", () => {
    const socket = connect();
    handleWatchState(message());
    expect(currentScreen(state)).toBe("lobby");
    watchGame("g1");
    expect(socket.send.mock.calls).toEqual([WATCH]);
    handleWatchState(message({ game_id: "g2" }));
    expect(currentScreen(state)).toBe("lobby");
    handleWatchState(message());
    expect(currentScreen(state)).toBe("game");
    expect(state.gameState.watching).toBe(true);
    expect(bottomPlayerId(state)).toBe("a");
    stopWatching();
    expect(currentScreen(state)).toBe("lobby");
    handleWatchState(message()); // was on its way
    expect(currentScreen(state)).toBe("lobby");
  });

  it("goes on after a lost connection, unless the game has ended meanwhile", () => {
    connect();
    watchGame("g1");
    handleWatchState(message());
    const socket = connect();
    handleActiveGame({ data: { game_id: "" } });
    expect(socket.send.mock.calls).toEqual([WATCH]);
    expect(currentScreen(state)).toBe("game");
    handleError({ code: "game_finished", message: "" });
    expect(currentScreen(state)).toBe("lobby");
  });

  it("gives way to the player's own game", () => {
    connect();
    watchGame("g1");
    handleWatchState(message());
    handleNewGame("own");
    expect(state.gameState).toMatchObject({ gameId: "own", watching: false });
    handleWatchState(message());
    expect(state.gameState.gameId).toBe("own");

    resetState();
    setState({ playerId: "me" });
    connect();
    watchGame("g1");
    handleWatchState(message());
    void updateGameState(message({ game_id: "own", hand: ["7H"] }));
    expect(state.gameState).toMatchObject({ gameId: "own", watching: false, hand: ["7H"] });
  });

  it("names the winner at the end", () => {
    const end = message({ finished: true, winner: "b", finish_reason: "give_up" });
    const result = describeWatched(end);
    expect(result.watchedWinner).toBe("Ann");
    expect(resultReason(result)).toBe("Bob gave up.");
    expect(describeWatched({ ...end, winner: "" }).outcome).toBe("draw");
  });
});

describe("the list of games to watch", () => {
  const texts: Record<string, string> = {};
  let rows: unknown[];
  let picked: boolean;
  let searchHidden: boolean;
  let popstate: () => void;
  let wide: boolean;
  const games = (kind: string, n: number) =>
    Array.from({ length: n }, (_, i) => ({ game_id: `${kind}${i}`, kind, players: [], deck_size: 1, elapsed_time: 5 }));

  beforeEach(() => {
    wide = false;
    const element = () => ({ dataset: {}, addEventListener: () => {}, append: () => {}, setAttribute: () => {} });
    const known: Record<string, object> = {
      watchRows: { replaceChildren: (...list: unknown[]) => (rows = list) },
      watchColumns: { dataset: {}, classList: { toggle: (_: string, on: boolean) => (picked = on) } },
      watchSearchBtn: { classList: { toggle: (_: string, on: boolean) => (searchHidden = on) } },
      watchGame: { set textContent(text: string) { texts.game = text; } },
      watchStatus: { set textContent(text: string) { texts.status = text; } },
    };
    vi.stubGlobal("document", {
      getElementById: (id: string) => known[id] ?? null, querySelector: () => null, querySelectorAll: () => [], createElement: element,
    });
    const entries: unknown[] = [null];
    vi.stubGlobal("history", {
      get state() { return entries.at(-1); },
      pushState: vi.fn((entry: unknown) => entries.push(entry)),
      replaceState: vi.fn((entry: unknown) => (entries[entries.length - 1] = entry)),
      back: vi.fn(() => { entries.pop(); popstate(); }),
    });
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {} });
    vi.stubGlobal("WebSocket", FakeWebSocket);
    vi.stubGlobal("matchMedia", () => ({ matches: wide }));
    vi.stubGlobal("window", globalThis);
    vi.stubGlobal("addEventListener", (_: string, listener: () => void) => (popstate = listener));
    initWatchList();
    resetState();
    setState({ playerId: "me" });
    connect();
  });
  afterEach(() => {
    closeWatchList();
    vi.unstubAllGlobals();
  });

  it("has only the games of the chosen kind, and says when there are more", () => {
    openWatchList("uno");
    handleGames({ games: [...games("durak", 3), ...games("uno", 10)], count_by_kind: { durak: 3, uno: 12 } });
    expect(picked).toBe(true);
    expect(rows).toHaveLength(10);
    expect(texts.status).toContain("12");
    expect(searchHidden).toBe(true);
  });

  it("offers to search in a game that nobody plays, and understands an older server", () => {
    openWatchList("uno");
    handleGames({ games: games("durak", 3) });
    expect(rows).toHaveLength(0);
    expect(searchHidden).toBe(false);
    openWatchedKind();
    expect(state).toMatchObject({ gamePage: true, chosenKind: "uno" });
    expect(history.back).not.toHaveBeenCalled(); // it would close the page of the game
  });

  it("goes back to the page of the game, or to all games", () => {
    openWatchList("uno");
    history.back();
    handleGames({ games: games("uno", 1) });
    expect(rows).toHaveLength(0); // closed
    openWatchList("uno");
    showWatchKinds();
    expect(picked).toBe(false);
    handleGames({ games: games("durak", 1) });
    expect(rows).toHaveLength(1); // still open
  });

  it("leaves the history alone on a wide window, where the kinds stay on the screen", () => {
    wide = true;
    openWatchList("uno");
    closeWatchList();
    expect(history.pushState).not.toHaveBeenCalled();
    expect(history.back).not.toHaveBeenCalled();
  });
});
