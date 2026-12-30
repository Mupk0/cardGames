import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { resetState, setState, state } from "./state";

const mocks = vi.hoisted(() => ({
  onMessage: vi.fn(),
  onReconnectFailed: vi.fn(),
  handleError: vi.fn(),
  resetRetryState: vi.fn(),
  retryConnection: vi.fn(),
  logout: vi.fn(),
  giveWayToOtherTab: vi.fn(),
  refreshSession: vi.fn(),
  fetch: vi.fn(),
}));

vi.mock("./errorHandler", () => ({
  handleError: mocks.handleError,
  ErrorCategory: { NETWORK: "network", AUTHENTICATION: "auth" },
  ErrorSeverity: { MEDIUM: "medium", HIGH: "high" },
}));

vi.mock("./websocketRetry", () => ({
  resetRetryState: mocks.resetRetryState,
  retryConnection: mocks.retryConnection,
}));

vi.mock("./logout", () => ({ logout: mocks.logout, giveWayToOtherTab: mocks.giveWayToOtherTab }));
vi.mock("./tokens", () => ({ refreshSession: mocks.refreshSession, setTokenRenewalHandler: vi.fn() }));

vi.mock("../env", () => ({
  apiUrl: (path: string) => path,
  gameWebSocketUrl: (ticket: string) => `ws://test.example/ws?ticket=${encodeURIComponent(ticket)}`,
}));

import {
  connectWebSocket,
  playInThisTab,
  reconnectAfterOffline,
  reconnectNow,
  reconnectWebSocketAfterAccessRefresh,
  setConnectionHandlers,
} from "./websocket";

const OPEN = 1;
const CONNECTING = 0;

class MockWebSocket {
  static OPEN = OPEN;
  static CONNECTING = CONNECTING;
  static CLOSED = 3;
  static last: MockWebSocket | null = null;
  static opens = true;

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
      if (!MockWebSocket.opens) return;
      this.readyState = OPEN;
      this.onopen?.(new Event("open"));
    });
  }

  send = vi.fn();

  close(): void {}
}

const storage = new Map<string, string>();

const ticketResponse = () => new Response(JSON.stringify({ status: "ok", data: { ticket: "t1" } }));

describe("connectWebSocket (mocked WebSocket)", () => {
  beforeAll(() => {
    vi.stubGlobal("WebSocket", MockWebSocket);
    vi.stubGlobal("fetch", mocks.fetch);
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => storage.set(key, value),
      removeItem: (key: string) => storage.delete(key),
    });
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
    resetState();
    storage.clear();
    vi.clearAllMocks();
    mocks.giveWayToOtherTab.mockImplementation(() => setState({ otherTab: true, socket: null, connected: false }));
    MockWebSocket.last = null;
    setState({ playerId: "p1", authToken: "tok" });
    setConnectionHandlers({ onMessage: mocks.onMessage, onReconnectFailed: mocks.onReconnectFailed });
    mocks.fetch.mockReset().mockImplementation(async () => ticketResponse());
    void connectWebSocket();
    await vi.waitFor(() => expect(MockWebSocket.last?.send).toHaveBeenCalledWith('{"type":"get_active_game"}'));
  });

  it("does not wait for the game when there is no connection", async () => {
    MockWebSocket.last!.readyState = MockWebSocket.CLOSED;
    setState({ connected: false });
    playInThisTab();
    expect(state.entering).toBe(true);
    await vi.waitFor(() => expect(state.connected).toBe(true));
    expect(state.entering).toBe(true); // until the server answers
    MockWebSocket.last!.readyState = MockWebSocket.CLOSED;
    MockWebSocket.last!.onclose?.({ code: 1006, type: "close", reason: "" } as CloseEvent);
    expect(state.entering).toBe(false);

    mocks.fetch.mockRejectedValue(new TypeError("Failed to fetch"));
    playInThisTab();
    expect(state.entering).toBe(true);
    await vi.waitFor(() => expect(state.entering).toBe(false));
  });

  it("knows whether it is connected", () => {
    expect(state.connected).toBe(true);
    MockWebSocket.last!.readyState = MockWebSocket.CLOSED;
    MockWebSocket.last!.onclose?.({ code: 1006, type: "close", reason: "" } as CloseEvent);
    expect(state.connected).toBe(false);
  });

  it("gives up a connection that does not open", async () => {
    vi.useFakeTimers();
    try {
      MockWebSocket.opens = false;
      setState({ socket: null });
      await connectWebSocket();
      const close = vi.spyOn(MockWebSocket.last!, "close");
      vi.advanceTimersByTime(15_000);
      expect(close).toHaveBeenCalledTimes(1);
    } finally {
      MockWebSocket.opens = true;
      vi.useRealTimers();
    }
  });

  it("passes parsed messages on", () => {
    expect(MockWebSocket.last!.url).toBe("ws://test.example/ws?ticket=t1");
    MockWebSocket.last!.onmessage?.({ data: '{"type":"lobby_update","online":3,"searching":1}' } as MessageEvent);
    expect(mocks.onMessage).toHaveBeenCalledWith({ type: "lobby_update", online: 3, searching: 1 });
  });

  it("reports parse errors via centralized handler", () => {
    const sock = MockWebSocket.last!;
    sock.onmessage?.({ data: "not-json" } as MessageEvent);
    expect(mocks.handleError).toHaveBeenCalled();
    expect(mocks.onMessage).not.toHaveBeenCalled();
  });

  it("keeps the search while reconnecting and tells when the attempts run out", () => {
    setState({ isSearchingForGame: true });
    MockWebSocket.last!.onclose?.({ code: 1006, type: "close", reason: "" } as CloseEvent);
    expect(state.isSearchingForGame).toBe(true);
    expect(mocks.onReconnectFailed).not.toHaveBeenCalled();

    const onFailure = mocks.retryConnection.mock.calls[0][2];
    onFailure();
    expect(mocks.onReconnectFailed).toHaveBeenCalledTimes(1);
  });

  describe("when the game is opened in another tab", () => {
    const close = (code: number) => {
      MockWebSocket.last!.readyState = MockWebSocket.CLOSED;
      MockWebSocket.last!.onclose?.({ code, type: "close", reason: "" } as CloseEvent);
    };
    const openOtherTab = () => {
      storage.set("playerId", "p1");
      storage.set("activeTab", "another tab");
    };
    /** Everything that connects without being asked by the player. */
    const reconnectByItself = async () => {
      reconnectNow();
      reconnectAfterOffline();
      reconnectWebSocketAfterAccessRefresh();
      await connectWebSocket();
    };

    beforeEach(() => mocks.fetch.mockClear());

    it("gives way once and does not come back by itself", async () => {
      close(4004);
      expect(mocks.giveWayToOtherTab).toHaveBeenCalledTimes(1);
      expect(mocks.retryConnection).not.toHaveBeenCalled();
      expect(mocks.logout).not.toHaveBeenCalled();

      await reconnectByItself();
      expect(mocks.fetch).not.toHaveBeenCalled();
      expect(mocks.giveWayToOtherTab).toHaveBeenCalledTimes(1);
    });

    it("gives way even if it had no connection at that moment", async () => {
      close(1006);
      expect(mocks.retryConnection).toHaveBeenCalledTimes(1);
      openOtherTab();
      mocks.retryConnection.mock.calls[0][0](); // the next attempt
      expect(mocks.giveWayToOtherTab).toHaveBeenCalledTimes(1);
      await reconnectByItself();
      expect(mocks.fetch).not.toHaveBeenCalled();
    });

    it("gives way if the other tab is opened while this one is connecting", async () => {
      close(1006);
      const last = MockWebSocket.last;
      const connecting = connectWebSocket();
      openOtherTab();
      await connecting;
      expect(MockWebSocket.last).toBe(last);
      expect(state.otherTab).toBe(true);
    });

    it("takes the game back when the player asks", async () => {
      openOtherTab();
      close(4004);
      const last = MockWebSocket.last;
      playInThisTab();
      expect(state.otherTab).toBe(false);
      await vi.waitFor(() => expect(state.connected).toBe(true));
      expect(MockWebSocket.last).not.toBe(last);
      expect(storage.get("activeTab")).not.toBe("another tab");
      close(1006); // a usual loss of the connection
      expect(mocks.retryConnection).toHaveBeenCalledTimes(1);
    });

    it("does not give way to its own newer connection", async () => {
      const old = MockWebSocket.last!;
      old.readyState = 2; // closing
      await connectWebSocket();
      expect(MockWebSocket.last).not.toBe(old);
      old.onclose?.({ code: 4004, type: "close", reason: "" } as CloseEvent);
      expect(mocks.giveWayToOtherTab).not.toHaveBeenCalled();
    });

    it("does not give way to another account", async () => {
      openOtherTab();
      storage.set("playerId", "p2");
      close(1006);
      await connectWebSocket();
      expect(mocks.giveWayToOtherTab).not.toHaveBeenCalled();
      expect(mocks.fetch).toHaveBeenCalledTimes(1);
    });
  });

  describe("when a ticket is refused", () => {
    beforeEach(() => {
      setState({ socket: null });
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
      setState({ authToken: "" });
      mocks.refreshSession.mockImplementation(async () => {
        expect(mocks.fetch).not.toHaveBeenCalled();
        setState({ authToken: "new" });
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
      expect(mocks.logout).toHaveBeenCalledExactlyOnceWith(true); // which shows the only message about it
      expect(mocks.handleError).not.toHaveBeenCalled();
    });

    it("keeps the session and retries if the server is down", async () => {
      mocks.fetch.mockRejectedValue(new TypeError("network"));
      await connectWebSocket();
      expect(mocks.retryConnection).toHaveBeenCalledTimes(1);
      expect(mocks.logout).not.toHaveBeenCalled();
    });

    it("does not connect if the user logged out meanwhile", async () => {
      const connecting = connectWebSocket();
      setState({ playerId: "", authToken: "" });
      await connecting;
      expect(MockWebSocket.last).toBeNull();
    });
  });
});
