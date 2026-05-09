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
  handleErrorCentralized: vi.fn(),
  syncConnectionBadge: vi.fn(),
  resetRetryState: vi.fn(),
  retryConnection: vi.fn(),
  logout: vi.fn(),
  tryRefreshSession: vi.fn(),
}));

vi.mock("./lobby", () => ({
  getActiveGame: mocks.getActiveGame,
  handleActiveGame: mocks.handleActiveGame,
  handleError: mocks.lobbyHandleError,
  handleNewGame: mocks.handleNewGame,
  handleUserInfo: mocks.handleUserInfo,
  loadUserStats: mocks.loadUserStats,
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
  tryRefreshSession: mocks.tryRefreshSession,
}));

vi.mock("../env", () => ({
  gameWebSocketUrl: (token: string) => `ws://test.example/ws?token=${encodeURIComponent(token)}`,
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

describe("connectWebSocket (mocked WebSocket)", () => {
  beforeAll(() => {
    vi.stubGlobal("WebSocket", MockWebSocket);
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
    state.authToken = "tok";
    connectWebSocket();
    await vi.waitFor(() => expect(mocks.getActiveGame).toHaveBeenCalled());
  });

  it("delivers lobby_update to updateLobby after parse", () => {
    const sock = MockWebSocket.last;
    expect(sock).toBeTruthy();
    expect(sock!.url).toContain("token=tok");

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
});
