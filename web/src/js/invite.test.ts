import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { cancelInvite, continueInvite, createInvite, handleInvite, handleInviteClosed, inviteLink, readInviteLink } from "./invite";
import { handleActiveGame, handleError, handleNewGame } from "./lobby";
import { showInfo, showWarning } from "./notifications";
import { currentScreen, resetState, setState, state } from "./state";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showSuccess: vi.fn(), showWarning: vi.fn() }));
vi.mock("./websocket", () => ({ connectWebSocket: vi.fn() }));

const CREATE = ['{"type":"create_invite","kind":"durak"}'];
const JOIN = ['{"type":"accept_invite","code":"ABC"}'];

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

describe("a game by a link", () => {
  const address = { origin: "https://cards.test", pathname: "/", search: "" };

  beforeAll(() => {
    vi.stubGlobal("WebSocket", FakeWebSocket);
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null, querySelectorAll: () => [] });
    vi.stubGlobal("location", address);
    vi.stubGlobal("history", { replaceState: () => (address.search = "") });
  });
  afterAll(() => {
    vi.unstubAllGlobals();
  });
  beforeEach(() => {
    vi.clearAllMocks();
    resetState();
    setState({ playerId: "me" });
    address.search = "";
  });

  it("makes a link that it can read", () => {
    address.search = new URL(inviteLink("ABC")).search;
    readInviteLink();
    expect(state.openedInvite).toBe("ABC");
  });

  it.each(["", "?invite=", "?invite=<b>", "?other=ABC"])("ignores the address %j", (search) => {
    address.search = search;
    readInviteLink();
    expect(state.openedInvite).toBe("");
  });

  it("asks when the player is connected, and again on a new connection only", () => {
    address.search = "?invite=ABC";
    readInviteLink();
    const first = connect();
    handleActiveGame({});
    handleActiveGame({});
    expect(first.send.mock.calls).toEqual([JOIN]);
    expect(address.search).toBe("?invite=ABC"); // not answered yet

    handleInvite({ code: "ABC", host: false });
    expect(address.search).toBe("");
    expect(currentScreen(state)).toBe("inviting");
    const second = connect();
    continueInvite();
    expect(second.send.mock.calls).toEqual([JOIN]);
  });

  it("warns the host about a new link when the old one has expired", () => {
    connect();
    createInvite();
    handleInvite({ code: "ABC", host: true });
    const socket = connect();
    handleActiveGame({});
    expect(socket.send.mock.calls).toEqual([CREATE]);
    handleInvite({ code: "ABC", host: true });
    expect(showWarning).not.toHaveBeenCalled();
    handleInvite({ code: "DEF", host: true });
    expect(showWarning).toHaveBeenCalledTimes(1);
  });

  it.each(["invite_not_found", "invite_taken", "already_in_game"])("ends after the error %s", (code) => {
    connect();
    address.search = "?invite=ABC";
    readInviteLink();
    handleError({ code, message: "" });
    expect(state.openedInvite).toBe("");
    expect(address.search).toBe("");
    expect(currentScreen(state)).toBe("lobby");
  });

  it("gives way to the game", () => {
    vi.useFakeTimers();
    handleInvite({ code: "ABC", host: true });
    handleNewGame("g1");
    expect(state.invite).toBeNull();
    expect(currentScreen(state)).toBe("loading"); // until its cards come
    vi.useRealTimers();
  });

  it("tells about an invite closed by the server, but not by the player", () => {
    connect();
    handleInvite({ code: "ABC", host: true });
    cancelInvite();
    handleInviteClosed();
    expect(showInfo).not.toHaveBeenCalled();
    handleInvite({ code: "ABC", host: false });
    handleInviteClosed();
    expect(showInfo).toHaveBeenCalledTimes(1);
    expect(currentScreen(state)).toBe("lobby");
  });
});
