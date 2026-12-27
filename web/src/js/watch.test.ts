import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import type { ServerGameStatePayload } from "../gameTypes";
import { describeWatched, resultReason } from "./gameUi/gameResult";
import { updateGameState } from "./game";
import { handleActiveGame, handleError, handleNewGame } from "./lobby";
import { bottomPlayerId, currentScreen, resetState, setState, state } from "./state";
import { stopGameTimer } from "./timers";
import { handleWatchState, stopWatching, watchGame } from "./watch";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showSuccess: vi.fn(), showWarning: vi.fn() }));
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

const message = (change: ServerGameStatePayload = {}): ServerGameStatePayload => ({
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
