import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { stateManager, state } from "./state";

const mocks = vi.hoisted(() => ({
  updateLobby: vi.fn(),
  handleNewGame: vi.fn(),
  updateGameState: vi.fn(),
  lobbyHandleError: vi.fn(),
  handleUserInfo: vi.fn(),
  handleActiveGame: vi.fn(),
  loadUserStats: vi.fn(),
  getActiveGame: vi.fn(),
  stopSearch: vi.fn(),
  handleErrorCentralized: vi.fn(),
  syncConnectionBadge: vi.fn(),
  resetRetryState: vi.fn(),
  retryConnection: vi.fn(),
  logout: vi.fn(),
  refreshSession: vi.fn(),
  fetch: vi.fn(),
}));

vi.mock("./lobby", () => ({
  getActiveGame: mocks.getActiveGame,
  handleActiveGame: mocks.handleActiveGame,
  handleError: mocks.lobbyHandleError,
  handleNewGame: mocks.handleNewGame,
  handleUserInfo: mocks.handleUserInfo,
  loadUserStats: mocks.loadUserStats,
  stopSearch: mocks.stopSearch,
  updateLobby: mocks.updateLobby,
}));

vi.mock("./game", () => ({
  updateGameState: mocks.updateGameState,
}));

vi.mock("./errorHandler", () => ({
  handleError: mocks.handleErrorCentralized,
  ErrorCategory: { NETWORK: "network", AUTHENTICATION: "auth" },
  ErrorSeverity: { MEDIUM: "medium", HIGH: "high" },
}));

vi.mock("./ui", () => ({
  syncConnectionBadge: mocks.syncConnectionBadge,
}));

vi.mock("./websocketRetry", () => ({
  resetRetryState: mocks.resetRetryState,
  retryConnection: mocks.retryConnection,
}));

vi.mock("./auth", () => ({
  logout: mocks.logout,
  refreshSession: mocks.refreshSession,
}));

vi.mock("../env", () => ({
  apiUrl: (path: string) => path,
  gameWebSocketUrl: (ticket: string) => `ws://test.example/ws?ticket=${encodeURIComponent(ticket)}`,
}));

import { connectWebSocket } from "./websocket";

const OPEN = 1;
const CONNECTING = 0;

class MockWebSocket {
  static OPEN = OPEN;
  static CONNECTING = CONNECTING;
  static CLOSED = 3;
  static last: MockWebSocket | null = null;

  readyState: number;
  url: string;
  onopen: ((ev: Event) => void) | null = null;
  onmessage: ((ev: MessageEvent) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  onclose: ((ev: CloseEvent) => void) | null = null;

  constructor(url: string) {
    this.url = url;
    this.readyState = CONNECTING;
    MockWebSocket.last = this;
    queueMicrotask(() => {
      this.readyState = OPEN;
      this.onopen?.(new Event("open"));
    });
  }

  send(): void {}

  close(): void {}
}

const ticketResponse = () => new Response(JSON.stringify({ status: "ok", data: { ticket: "t1" } }));

describe("connectWebSocket (mocked WebSocket)", () => {
  beforeAll(() => {
    vi.stubGlobal("WebSocket", MockWebSocket);
    vi.stubGlobal("fetch", mocks.fetch);
    // `connectWebSocket` calls `log` → `document.getElementById`; node test env has no DOM.
    vi.stubGlobal(
      "document",
      { getElementById: (): null => null } as unknown as Document
    );
  });

  afterAll(() => {
    vi.unstubAllGlobals();
  });

  beforeEach(async () => {
    stateManager.reset();
    vi.clearAllMocks();
    MockWebSocket.last = null;
    state.playerId = "p1";
    state.authToken = "tok";
    mocks.fetch.mockReset().mockImplementation(async () => ticketResponse());
    void connectWebSocket();
    await vi.waitFor(() => expect(mocks.getActiveGame).toHaveBeenCalled());
  });

  it("delivers lobby_update to updateLobby after parse", () => {
    const sock = MockWebSocket.last;
    expect(sock).toBeTruthy();
    expect(sock!.url).toBe("ws://test.example/ws?ticket=t1");

    sock!.onmessage?.({
      data: '{"type":"lobby_update","lobby_players":[{"id":"u1","username":"a"}]}',
    } as MessageEvent);

    expect(mocks.updateLobby).toHaveBeenCalledWith([{ id: "u1", username: "a" }]);
  });

  it("delivers game_state to updateGameState", () => {
    const sock = MockWebSocket.last!;
    sock.onmessage?.({
      data: '{"type":"game_state","game_id":"g1","phase":"attack"}',
    } as MessageEvent);

    expect(mocks.updateGameState).toHaveBeenCalledWith(
      expect.objectContaining({ type: "game_state", game_id: "g1", phase: "attack" })
    );
  });

  it("delivers new_game to handleNewGame", () => {
    const sock = MockWebSocket.last!;
    sock.onmessage?.({ data: '{"type":"new_game","game_id":"ng"}' } as MessageEvent);
    expect(mocks.handleNewGame).toHaveBeenCalledWith("ng");
  });

  it("reports parse errors via centralized handler", () => {
    const sock = MockWebSocket.last!;
    sock.onmessage?.({ data: "not-json" } as MessageEvent);
    expect(mocks.handleErrorCentralized).toHaveBeenCalled();
    expect(mocks.updateLobby).not.toHaveBeenCalled();
  });

  it("keeps the search while reconnecting and stops it when the attempts run out", () => {
    state.isSearchingForGame = true;
    MockWebSocket.last!.onclose?.({ code: 1006, type: "close", reason: "" } as CloseEvent);
    expect(state.isSearchingForGame).toBe(true);
    expect(mocks.stopSearch).not.toHaveBeenCalled();

    const onFailure = mocks.retryConnection.mock.calls[0][2];
    onFailure();
    expect(mocks.stopSearch).toHaveBeenCalledTimes(1);
  });

  describe("when a ticket is refused", () => {
    beforeEach(() => {
      state.socket = null;
      MockWebSocket.last = null;
      vi.clearAllMocks();
    });

    it("sends the access token only in a header", async () => {
      await connectWebSocket();
      expect(mocks.fetch).toHaveBeenCalledWith(
        "/api/ws-ticket",
        expect.objectContaining({ headers: { Authorization: "Bearer tok" } })
      );
    });

    it("renews an expired session and connects", async () => {
      mocks.fetch.mockResolvedValueOnce(new Response("{}", { status: 401 }));
      mocks.refreshSession.mockResolvedValue("renewed");
      await connectWebSocket();
      expect(MockWebSocket.last).toBeTruthy();
      expect(mocks.logout).not.toHaveBeenCalled();
    });

    it("gets an access token first after a page reload", async () => {
      state.authToken = "";
      mocks.refreshSession.mockImplementation(async () => {
        expect(mocks.fetch).not.toHaveBeenCalled();
        state.authToken = "new";
        return "renewed";
      });
      await connectWebSocket();
      expect(mocks.fetch).toHaveBeenCalledTimes(1);
      expect(MockWebSocket.last).toBeTruthy();
    });

    it("logs out if the session cannot be renewed", async () => {
      mocks.fetch.mockResolvedValue(new Response("{}", { status: 401 }));
      mocks.refreshSession.mockResolvedValue("rejected");
      await connectWebSocket();
      expect(MockWebSocket.last).toBeNull();
      expect(mocks.logout).toHaveBeenCalledWith(true);
    });

    it("keeps the session and retries if the server is down", async () => {
      mocks.fetch.mockRejectedValue(new TypeError("network"));
      await connectWebSocket();
      expect(mocks.retryConnection).toHaveBeenCalledTimes(1);
      expect(mocks.logout).not.toHaveBeenCalled();
    });

    it("does not connect if the user logged out meanwhile", async () => {
      const connecting = connectWebSocket();
      state.playerId = state.authToken = "";
      await connecting;
      expect(MockWebSocket.last).toBeNull();
    });
  });
});
