import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { handleActiveGame, handleError, stopSearch, toggleSearch } from "./lobby";
import { state, stateManager } from "./state";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));
vi.mock("./websocket", async () => {
  const { state } = await import("./state");
  return {
    connectWebSocket: vi.fn(),
    sendMessage: (message: unknown) => {
      if (state.socket?.readyState !== WebSocket.OPEN) return false;
      state.socket.send(JSON.stringify(message));
      return true;
    },
  };
});

const START = '{"type":"set_ready","ready":true}';
const STOP = '{"type":"set_ready","ready":false}';

class FakeWebSocket {
  static OPEN = 1;
  static CLOSED = 3;
  readyState = FakeWebSocket.OPEN;
  send = vi.fn();
}

function connect(): FakeWebSocket {
  const socket = new FakeWebSocket();
  state.socket = socket as unknown as WebSocket;
  return socket;
}

describe("search for an opponent", () => {
  beforeAll(() => {
    vi.stubGlobal("WebSocket", FakeWebSocket);
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null });
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {}, removeItem: () => {} });
  });
  afterAll(() => {
    vi.unstubAllGlobals();
  });
  beforeEach(() => {
    stateManager.reset();
    state.playerId = "me";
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
    state.socket = null;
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

  it("needs a signed-in player", () => {
    state.playerId = "";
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
