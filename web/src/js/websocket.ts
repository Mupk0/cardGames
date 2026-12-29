// WebSocket module — wire encode/decode live in @wsproto (single place to swap format).

import { decodeServerWebSocketFrame } from "@wsproto";
import { gameWebSocketUrl } from "../env";
import { REQUEST_TIMEOUT_MS, request } from "./request";
import { t } from "../i18n/i18n";
import type { ServerMessage } from "../wsproto/messages.gen";
import { handleError, ErrorCategory, ErrorSeverity } from "./errorHandler";
import { giveWayToOtherTab, logout } from "./logout";
import { isConnected, sendMessage } from "./socket";
import { session, setState, state } from "./state";
import { refreshSession, setTokenRenewalHandler } from "./tokens";
import { log } from "./utils";
import { resetRetryState, retryConnection } from "./websocketRetry";

interface ConnectionHandlers {
  onMessage: (message: ServerMessage) => void;
  /** The attempts to reconnect go on, but the player has waited long enough to be told */
  onReconnectFailed: () => void;
}

let handlers: ConnectionHandlers = { onMessage: () => {}, onReconnectFailed: () => {} };

/** Set once by main.ts: the modules that handle messages also open the connection, so it cannot import them. */
export function setConnectionHandlers(value: ConnectionHandlers): void {
  handlers = value;
}

/** Asks for what the server does not send by itself. */
function requestPlayerData(): void {
  sendMessage({ type: "get_user_info" });
  sendMessage({ type: "get_active_game" });
}

/** The socket does not tell about it, see AppStateShape. */
function noteConnection(): void {
  const connected = isConnected();
  setState({ connected, ...(!connected && { startingGame: false, entering: false }) }); // the next connection tells about the game
}

/** Intentional WS close after proactive access-token refresh; onclose reconnects without backoff. */
let reconnectAfterAccessTokenRefresh = false;

/**
 * Apply a new access token on the wire: server keeps the JWT from the handshake, so open sockets
 * must reconnect. Uses a normal close so onclose skips exponential retry.
 */
export function reconnectWebSocketAfterAccessRefresh(): void {
  resetRetryState();
  const s = state.socket;
  if (s && (s.readyState === WebSocket.OPEN || s.readyState === WebSocket.CONNECTING)) {
    reconnectAfterAccessTokenRefresh = true;
    s.close(1000, "access token refreshed");
  } else {
    void connectWebSocket();
  }
}

function takeReconnectAfterAccessTokenRefresh(): boolean {
  if (!reconnectAfterAccessTokenRefresh) {
    return false;
  }
  reconnectAfterAccessTokenRefresh = false;
  return true;
}

/** Connects without waiting for the next attempt, e.g. when the player asks or returns to the page. */
export function reconnectNow(): void {
  if (!state.playerId || state.sessionExpired) return;
  const status = state.socket?.readyState;
  if (status === WebSocket.OPEN || status === WebSocket.CONNECTING) return;
  resetRetryState();
  void connectWebSocket();
}

/** After the network was lost, the old connection may look open for minutes although it is dead. */
export function reconnectAfterOffline(): void {
  const old = state.socket;
  if (old) {
    old.onopen = old.onmessage = old.onerror = old.onclose = null;
    old.close();
    setState({ socket: null, connected: false, startingGame: false });
  }
  reconnectNow();
}

/** Connects because the player has opened the page, signed in or asked to play here. Other tabs give way. */
export function playInThisTab(): void {
  session.claimTab();
  setState({ otherTab: false, entering: true });
  resetRetryState();
  void connectWebSocket();
}

/** Every connection but that of playInThisTab is automatic, and must not take the game from a newer tab. */
function gaveWay(): boolean {
  if (!state.otherTab && session.inOtherTab()) {
    console.debug("🗂️ The game is open in another tab");
    resetRetryState();
    giveWayToOtherTab();
  }
  return state.otherTab;
}

let requestingTicket = false;

type TicketResult = { ticket: string } | "unauthorized" | "unavailable";

/** Browsers cannot send the access token in a WebSocket header, so it is exchanged for a one-time ticket. */
async function requestTicket(): Promise<TicketResult> {
  try {
    const response = await request("/api/ws-ticket", {
      method: "POST",
      headers: { Authorization: `Bearer ${state.authToken}` },
    });
    if (response.status === 401) {
      return "unauthorized";
    }
    const ticket = response.ok ? (await response.json()).data?.ticket : undefined;
    return ticket ? { ticket } : "unavailable";
  } catch {
    return "unavailable";
  }
}

/** Like requestTicket, but renews an expired session once. */
async function requestTicketWithRefresh(): Promise<TicketResult> {
  // There is no access token after a page reload
  const result = state.authToken ? await requestTicket() : "unauthorized";
  if (result !== "unauthorized") {
    return result;
  }
  console.debug("🔒 No valid access token — refreshing the session");
  const refreshed = await refreshSession();
  if (refreshed === "renewed") {
    return requestTicket();
  }
  return refreshed === "rejected" ? "unauthorized" : "unavailable";
}

function endExpiredSession(): void {
  resetRetryState();
  setState({ sessionExpired: true });
  handleError(
    new Error("Session expired"),
    ErrorCategory.AUTHENTICATION,
    ErrorSeverity.HIGH,
    {},
    true
  );
  logout(true);
}

function scheduleReconnect(): void {
  if (!state.playerId || state.sessionExpired || state.otherTab) {
    return;
  }
  retryConnection(
    () => {
      if (
        state.playerId &&
        !state.sessionExpired &&
        (!state.socket || state.socket.readyState === WebSocket.CLOSED)
      ) {
        console.debug("🔄 Attempting to reconnect...");
        void connectWebSocket();
      }
    },
    () => {
      console.debug("✅ Connection restored successfully");
    },
    () => {
      log(t("journal.reconnectFailed"));
      handlers.onReconnectFailed();
    }
  );
}

export async function connectWebSocket(): Promise<void> {
  if (!state.playerId) {
    console.debug("⚠️ Cannot connect: not signed in");
    return;
  }
  if (gaveWay()) return;

  if (state.socket && state.socket.readyState === WebSocket.OPEN) {
    console.debug("✅ Already connected to server");
    requestPlayerData();
    return;
  }

  if (state.socket && state.socket.readyState === WebSocket.CONNECTING) {
    console.debug("⏳ Connection in progress...");
    return;
  }

  if (requestingTicket) {
    console.debug("⏳ Connection in progress...");
    return;
  }

  log(t("journal.connecting"));
  const playerId = state.playerId;
  requestingTicket = true;
  let result: TicketResult;
  try {
    result = await requestTicketWithRefresh();
  } finally {
    requestingTicket = false;
  }
  if (!state.playerId) {
    return; // logged out meanwhile
  }
  if (state.playerId !== playerId) {
    return connectWebSocket(); // another account signed in meanwhile
  }
  if (gaveWay()) return; // opened meanwhile
  if (result === "unauthorized") {
    endExpiredSession();
    return;
  }
  if (result === "unavailable") {
    log(t("journal.serverUnavailable"));
    setState({ entering: false });
    scheduleReconnect();
    return;
  }

  const socket = new WebSocket(gameWebSocketUrl(result.ticket));
  setState({ socket });
  // A network that swallows everything would keep it connecting for minutes
  const giveUp = setTimeout(() => {
    if (socket.readyState === WebSocket.CONNECTING) socket.close();
  }, REQUEST_TIMEOUT_MS);

  socket.onopen = () => {
    clearTimeout(giveUp);
    log(t("journal.connected"));
    resetRetryState();
    noteConnection();
    requestPlayerData();
  };

  socket.onmessage = (event: MessageEvent) => {
    const parsed = decodeServerWebSocketFrame(event.data);
    if (!parsed.ok) {
      const raw = String(event.data);
      handleError(
        new SyntaxError(`WebSocket payload: ${parsed.reason}`),
        ErrorCategory.NETWORK,
        ErrorSeverity.MEDIUM,
        { type: "message_parse_error", reason: parsed.reason, rawData: raw.substring(0, 100) },
        false
      );
      return;
    }
    handlers.onMessage(parsed.data as unknown as ServerMessage);
  };

  socket.onerror = (error: Event) => {
    handleError(
      error,
      ErrorCategory.NETWORK,
      ErrorSeverity.MEDIUM,
      { type: "websocket_error", readyState: socket.readyState },
      false
    );
  };

  socket.onclose = (event: CloseEvent) => {
    clearTimeout(giveUp);
    console.debug(`code: ${event.code} type: ${event.type} reason: ${event.reason}`);
    log(t("journal.disconnected"));
    noteConnection(); // a search goes on after reconnecting, see handleActiveGame

    if (event.code === 4004) {
      console.debug("🗂️ The game has been opened in another tab (4004)");
      reconnectAfterAccessTokenRefresh = false;
      if (state.socket !== socket) return; // this tab has a newer connection itself
      resetRetryState();
      giveWayToOtherTab();
      return;
    }

    if (takeReconnectAfterAccessTokenRefresh()) {
      console.debug("🔁 Reconnecting after access token refresh");
      resetRetryState();
      void connectWebSocket();
      return;
    }

    if (event.code === 4003) {
      console.debug("🔒 Session ended: logged out or signed in elsewhere (4003)");
      resetRetryState();
      setState({ sessionExpired: true });
      handleError(
        new Error("This session has ended: you logged out or signed in elsewhere."),
        ErrorCategory.AUTHENTICATION,
        ErrorSeverity.HIGH,
        { closeCode: event.code, reason: event.reason },
        true
      );
      logout(false);
      return;
    }

    if (event.code === 4001) {
      console.debug("🔒 Access token expired (4001)");
      resetRetryState();
      void connectWebSocket(); // renews the session
      return;
    }

    scheduleReconnect();
  };
}

setTokenRenewalHandler(reconnectWebSocketAfterAccessRefresh);
