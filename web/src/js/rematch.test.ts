import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { handleActiveGame, handleError, handleNewGame, toggleSearch } from "./lobby";
import { showError, showWarning } from "./notifications";
import { closeResult, declineRematch, handleRematch, offerRematch, renderRematch } from "./rematch";
import { resetState, setState, state } from "./state";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showSuccess: vi.fn(), showWarning: vi.fn() }));
vi.mock("./websocket", () => ({ connectWebSocket: vi.fn() }));

const OFFER = ['{"type":"offer_rematch"}'];
const DECLINE = ['{"type":"decline_rematch"}'];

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

describe("a rematch", () => {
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

  it("is offered only with a connection", () => {
    offerRematch();
    expect(showWarning).toHaveBeenCalledTimes(1);
    const socket = connect();
    offerRematch();
    expect(state.rematch).toBeNull(); // until the server confirms it
    expect(socket.send.mock.calls).toEqual([OFFER]);
  });

  it("follows the server, but not an unknown status", () => {
    for (const status of ["offered", "received", "closed", "expired"]) {
      handleRematch({ status });
      expect(state.rematch).toBe(status);
    }
    handleRematch({ status: "other" });
    expect(state.rematch).toBe("expired");
  });

  it("is impossible without the opponent, which is not an error for the player", () => {
    handleError({ code: "rematch_unavailable", message: "" });
    expect(state.rematch).toBe("closed");
    expect(showError).not.toHaveBeenCalled();
  });

  it("can be offered again after a refusal", () => {
    const button = { disabled: false, textContent: "", classList: { toggle: vi.fn() } };
    vi.spyOn(document, "getElementById").mockImplementation((id) => (id === "rematchBtn" ? (button as unknown as HTMLElement) : null));
    for (const [status, disabled] of [["offered", true], ["closed", false]] as const) {
      handleRematch({ status });
      renderRematch(false);
      expect(button.disabled).toBe(disabled);
    }
    vi.restoreAllMocks();
  });

  it("is taken back when the result is closed, but the offer of the opponent stays", () => {
    const socket = connect();
    handleRematch({ status: "received" });
    closeResult();
    expect(state.rematch).toBe("received");
    expect(socket.send).not.toHaveBeenCalled();
    handleRematch({ status: "offered" });
    closeResult();
    expect(state.rematch).toBeNull();
    expect(socket.send.mock.calls).toEqual([DECLINE]);
    declineRematch();
    expect(socket.send).toHaveBeenCalledTimes(2);
  });

  it("ends with the connection, the search and the game", () => {
    vi.useFakeTimers();
    connect();
    handleRematch({ status: "offered" });
    handleActiveGame({});
    expect(state.rematch).toBe("offered");
    connect();
    handleActiveGame({});
    expect(state.rematch).toBeNull();

    handleRematch({ status: "received" });
    toggleSearch();
    expect(state.rematch).toBeNull();
    handleRematch({ status: "received" });
    handleNewGame("g2");
    expect(state.rematch).toBeNull();
    vi.useRealTimers();
  });
});
