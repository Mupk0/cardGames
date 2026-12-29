import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { handleActiveGame, handleError, handleNewGame, rejoinGame, stopSearch, toggleSearch } from "./lobby";
import { currentScreen, emptyGameState, resetState, setGame, setState, state } from "./state";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));
vi.mock("./websocket", () => ({ connectWebSocket: vi.fn() }));

const START = '{"type":"set_ready","ready":true,"kind":"durak"}';
const STOP = '{"type":"set_ready","ready":false}';

class FakeWebSocket {
  static OPEN = 1;
  static CLOSED = 3;
  readyState = FakeWebSocket.OPEN;
  send = vi.fn();
}

function connect(): FakeWebSocket {
  const socket = new FakeWebSocket();
  setState({ socket: socket as unknown as WebSocket });
  return socket;
}

describe("search for an opponent", () => {
  beforeAll(() => {
    vi.stubGlobal("WebSocket", FakeWebSocket);
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null, querySelectorAll: () => [] });
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {}, removeItem: () => {} });
  });
  afterAll(() => {
    vi.unstubAllGlobals();
  });
  beforeEach(() => {
    resetState();
    setState({ playerId: "me" });
  });

  it("starts again on a new connection, once", () => {
    const first = connect();
    toggleSearch();
    handleActiveGame({});
    expect(first.send.mock.calls).toEqual([[START]]);

    const second = connect();
    handleActiveGame({});
    handleActiveGame({});
    expect(second.send.mock.calls).toEqual([[START]]);
    expect(state.isSearchingForGame).toBe(true);
  });

  it("begins after connecting if there was no connection", () => {
    toggleSearch();
    expect(state.isSearchingForGame).toBe(true);
    const socket = connect();
    handleActiveGame({});
    expect(socket.send.mock.calls).toEqual([[START]]);
  });

  it("does not start again if it was cancelled without a connection", () => {
    connect();
    toggleSearch();
    setState({ socket: null });
    toggleSearch();
    const socket = connect();
    handleActiveGame({});
    expect(socket.send).not.toHaveBeenCalled();
  });

  it("does not start again if a game has been found", () => {
    connect();
    toggleSearch();
    const socket = connect();
    handleActiveGame({ data: { game_id: "g1" } });
    expect(state.isSearchingForGame).toBe(false);
    expect(socket.send).not.toHaveBeenCalled();
  });

  it("can be started again after a cancellation", () => {
    const socket = connect();
    toggleSearch();
    stopSearch();
    toggleSearch();
    expect(socket.send.mock.calls).toEqual([[START], [STOP], [START]]);
  });

  it("ends if the server could not start it, and can be started again", () => {
    const socket = connect();
    toggleSearch();
    handleError({ code: "server_error", message: "" });
    expect(state.isSearchingForGame).toBe(true);
    handleError({ code: "search_failed", message: "" });
    expect(state.isSearchingForGame).toBe(false);
    toggleSearch();
    expect(socket.send.mock.calls).toEqual([[START], [START]]);
  });

  it("gives way to the game, without the cards of the previous one", () => {
    vi.useFakeTimers();
    connect();
    setGame({ hand: ["7S"], durak: { ...state.gameState.durak, tableCards: { "7H": "" } } });
    toggleSearch();
    handleNewGame("g2");
    expect(currentScreen(state)).toBe("loading"); // until its cards come
    expect(state.isSearchingForGame).toBe(false);
    expect(state.gameState).toMatchObject({ gameId: "g2", hand: [], durak: { tableCards: {} } });
    handleActiveGame({}); // the game has ended without us
    expect(currentScreen(state)).toBe("lobby");
    vi.useRealTimers();
  });

  it("is replaced by an offer to return to an active game", async () => {
    const socket = connect();
    handleActiveGame({ data: { game_id: "g1" } });
    expect(currentScreen(state)).toBe("rejoin");
    await rejoinGame();
    expect(currentScreen(state)).toBe("loading"); // until its cards come
    expect(socket.send.mock.calls).toEqual([['{"type":"get_game_state","game_id":"g1"}']]);
    handleActiveGame({ data: { game_id: "g1" } }); // a repeated answer does not close the table
    expect(currentScreen(state)).toBe("loading"); // until its cards come
  });

  it("shows the lobby or the game only after the server has told about it", () => {
    connect();
    setState({ entering: true });
    expect(currentScreen(state)).toBe("loading");
    handleActiveGame({});
    expect(currentScreen(state)).toBe("lobby");
    setState({ entering: true });
    handleActiveGame({ data: { game_id: "g1" } });
    expect(currentScreen(state)).toBe("rejoin");
    setState({ entering: true, gameState: emptyGameState() });
    handleError({ code: "server_error", message: "" });
    expect(currentScreen(state)).toBe("lobby");
  });

  it("needs a signed-in player", () => {
    setState({ playerId: "" });
    vi.stubGlobal("requestAnimationFrame", () => 0);
    vi.stubGlobal("document", {
      getElementById: () => ({ appendChild: () => {} }),
      querySelector: () => null,
      createElementNS: () => ({ setAttribute: () => {}, append: () => {} }),
      createElement: () => ({ setAttribute: () => {}, appendChild: () => {}, classList: { add() {}, remove() {} } }),
    });
    toggleSearch();
    expect(state.isSearchingForGame).toBe(false);
  });
});
