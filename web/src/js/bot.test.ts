import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { acceptBot, declineBot, playBot, handleBotOffer, hasBot, withShownNames } from "./bot";
import { handleActiveGame, handleError, stopSearch, toggleSearch } from "./lobby";
import { showError, showWarning } from "./notifications";
import { currentScreen, resetState, setState, state } from "./state";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));
vi.mock("./websocket", () => ({ connectWebSocket: vi.fn() }));

class FakeWebSocket {
  static OPEN = 1;
  readyState = FakeWebSocket.OPEN;
  send = vi.fn();
}

function connect(): FakeWebSocket {
  const socket = new FakeWebSocket();
  setState({ socket: socket as unknown as WebSocket });
  return socket;
}

describe("a game with the bot", () => {
  beforeAll(() => {
    vi.stubGlobal("WebSocket", FakeWebSocket);
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null, querySelectorAll: () => [] });
  });
  afterAll(() => {
    vi.unstubAllGlobals();
  });
  beforeEach(() => {
    vi.clearAllMocks();
    resetState();
    setState({ playerId: "me" });
  });

  it("is offered only during a search", () => {
    connect();
    handleBotOffer();
    expect(state.botOffer).toBeNull();
    toggleSearch();
    handleBotOffer();
    expect(state.botOffer).toBe("offered");
    stopSearch();
    expect(state.botOffer).toBeNull();
  });

  it("can be accepted", () => {
    const socket = connect();
    toggleSearch();
    handleBotOffer();
    acceptBot();
    expect(socket.send).toHaveBeenLastCalledWith('{"type":"accept_bot"}');
    expect(state.botOffer).toBeNull();
    expect(currentScreen(state)).toBe("loading");
    handleError({ code: "bot_unavailable", message: "" });
    expect(currentScreen(state)).toBe("searching");
  });

  it("can be asked for without a search", () => {
    const socket = connect();
    setState({ chosenKind: "twenty_one" });
    playBot();
    expect(socket.send).toHaveBeenLastCalledWith('{"type":"accept_bot","kind":"twenty_one"}');
    expect(currentScreen(state)).toBe("loading");
    handleActiveGame({}); // the connection was lost, and there is no game
    expect(currentScreen(state)).toBe("lobby");
  });

  it("cannot be accepted without a connection", () => {
    connect();
    toggleSearch();
    handleBotOffer();
    setState({ socket: null });
    acceptBot();
    expect(showWarning).toHaveBeenCalledTimes(1);
  });

  it("is not offered again in the same search, even on a new connection", () => {
    const socket = connect();
    toggleSearch();
    handleBotOffer();
    declineBot();
    expect(state.isSearchingForGame).toBe(true);
    expect(socket.send).toHaveBeenCalledTimes(1); // the start of the search
    connect();
    handleActiveGame({});
    handleBotOffer();
    expect(state.botOffer).toBe("declined");

    stopSearch();
    toggleSearch();
    handleBotOffer();
    expect(state.botOffer).toBe("offered");
  });

  it("is forgotten by the server together with the connection", () => {
    connect();
    toggleSearch();
    handleBotOffer();
    connect();
    handleActiveGame({});
    expect(state.isSearchingForGame).toBe(true);
    expect(state.botOffer).toBeNull();
  });

  it("does not end the search if it cannot start", () => {
    connect();
    toggleSearch();
    handleError({ code: "bot_unavailable", message: "" });
    expect(state.isSearchingForGame).toBe(true);
    expect(showError).toHaveBeenCalledTimes(1);
  });

  it("shows a translated name only for the bot", () => {
    const players = [{ id: "me", username: "Bot" }, { id: "b", username: "Robot", bot: true }];
    expect(withShownNames({ players }).players?.map((p) => p.username)).toEqual(["Bot", "Bot"]);
    expect(hasBot(players)).toBe(true);
    expect(hasBot(players.slice(0, 1))).toBe(false);
  });
});
