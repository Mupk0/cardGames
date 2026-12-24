// WebSocket module — wire encode/decode live in @wsproto (single place to swap format).

import { decodeServerWebSocketFrame, encodeClientMessage } from "@wsproto";
import { apiUrl, gameWebSocketUrl } from "../env";
import type { LobbyPlayer, ServerGameStatePayload } from "../gameTypes";
import { SERVER_MESSAGE_TYPES } from "../wsConstants";
import type { ClientJSONMessage } from "../wsConstants";
import { logout, refreshSession } from "./auth";
import { handleError as handleErrorCentralized, ErrorCategory, ErrorSeverity } from "./errorHandler";
import { updateGameState } from "./game";
import {
  getActiveGame,
  handleActiveGame,
  handleError,
  handleNewGame,
  handleUserInfo,
  loadUserStats,
  updateLobby,
} from "./lobby";
import { state } from "./state";
import { syncConnectionBadge } from "./ui";
import { log } from "./utils";
import { resetRetryState, retryConnection } from "./websocketRetry";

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

interface ServerMessage {
  type: string;
  lobby_players?: unknown[];
  game_id?: string;
  lobby_players_count?: number;
  [key: string]: unknown;
}

let requestingTicket = false;

type TicketResult = { ticket: string } | "unauthorized" | "unavailable";

/** Browsers cannot send the access token in a WebSocket header, so it is exchanged for a one-time ticket. */
async function requestTicket(): Promise<TicketResult> {
  try {
    const response = await fetch(apiUrl("/api/ws-ticket"), {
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
  log("🔒 No valid access token — refreshing the session");
  const refreshed = await refreshSession();
  if (refreshed === "renewed") {
    return requestTicket();
  }
  return refreshed === "rejected" ? "unauthorized" : "unavailable";
}

function endExpiredSession(): void {
  resetRetryState();
  state.sessionExpired = true;
  handleErrorCentralized(
    new Error("Session expired"),
    ErrorCategory.AUTHENTICATION,
    ErrorSeverity.HIGH,
    {},
    true
  );
  logout(true);
}

function scheduleReconnect(): void {
  if (!state.playerId || state.sessionExpired) {
    return;
  }
  retryConnection(
    () => {
      if (
        state.playerId &&
        !state.sessionExpired &&
        (!state.socket || state.socket.readyState === WebSocket.CLOSED)
      ) {
        log("🔄 Attempting to reconnect...");
        void connectWebSocket();
      }
    },
    () => {
      log("✅ Connection restored successfully");
    },
    () => {
      log("❌ Failed to reconnect after all attempts");
    }
  );
}

export async function connectWebSocket(): Promise<void> {
  if (!state.playerId) {
    log("⚠️ Cannot connect: not signed in");
    return;
  }

  if (state.socket && state.socket.readyState === WebSocket.OPEN) {
    log("✅ Already connected to server");
    getActiveGame();
    loadUserStats();
    return;
  }

  if (state.socket && state.socket.readyState === WebSocket.CONNECTING) {
    log("⏳ Connection in progress...");
    return;
  }

  if (requestingTicket) {
    log("⏳ Connection in progress...");
    return;
  }

  log("🔌 Connecting to server for session management...");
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
  if (result === "unauthorized") {
    endExpiredSession();
    return;
  }
  if (result === "unavailable") {
    log("❌ Server is unavailable");
    scheduleReconnect();
    return;
  }

  state.socket = new WebSocket(gameWebSocketUrl(result.ticket));

  state.socket.onopen = () => {
    log("✅ Connected to server");
    resetRetryState();
    syncConnectionBadge();
    loadUserStats();
    getActiveGame();
  };

  state.socket.onmessage = (event: MessageEvent) => {
    const parsed = decodeServerWebSocketFrame(event.data);
    if (!parsed.ok) {
      const raw = String(event.data);
      handleErrorCentralized(
        new SyntaxError(`WebSocket payload: ${parsed.reason}`),
        ErrorCategory.NETWORK,
        ErrorSeverity.MEDIUM,
        { type: "message_parse_error", reason: parsed.reason, rawData: raw.substring(0, 100) },
        false
      );
      return;
    }
    handleMessage(parsed.data as ServerMessage);
  };

  state.socket.onerror = (error: Event) => {
    handleErrorCentralized(
      error,
      ErrorCategory.NETWORK,
      ErrorSeverity.MEDIUM,
      { type: "websocket_error", readyState: state.socket?.readyState },
      false
    );
  };

  state.socket.onclose = (event: CloseEvent) => {
    log(`code: ${event.code} type: ${event.type} reason: ${event.reason}`);
    log("❌ Disconnected from server");
    state.isSearchingForGame = false;
    syncConnectionBadge();

    if (takeReconnectAfterAccessTokenRefresh()) {
      log("🔁 Reconnecting after access token refresh");
      resetRetryState();
      void connectWebSocket();
      return;
    }

    if (event.code === 4003) {
      log("🔒 Session ended: logged out or signed in elsewhere (4003)");
      resetRetryState();
      state.sessionExpired = true;
      handleErrorCentralized(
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
      log("🔒 Access token expired (4001)");
      resetRetryState();
      void connectWebSocket(); // renews the session
      return;
    }

    scheduleReconnect();
  };
}

export function sendMessage(message: ClientJSONMessage): boolean {
  if (state.socket && state.socket.readyState === WebSocket.OPEN) {
    state.socket.send(encodeClientMessage(message));
    return true;
  }
  return false;
}

function handleMessage(data: ServerMessage): void {
  switch (data.type) {
    case SERVER_MESSAGE_TYPES.LOBBY_UPDATE:
      updateLobby((data.lobby_players as LobbyPlayer[]) || []);
      break;
    case SERVER_MESSAGE_TYPES.NEW_GAME:
      handleNewGame(data.game_id as string);
      break;
    case SERVER_MESSAGE_TYPES.GAME_STATE:
      // Full game_state payload from server (see docs/websocket_messages.md).
      updateGameState(data as ServerGameStatePayload);
      break;
    case SERVER_MESSAGE_TYPES.ERROR:
      handleError(data as never);
      break;
    case SERVER_MESSAGE_TYPES.USER_INFO:
      handleUserInfo(data as never);
      break;
    case SERVER_MESSAGE_TYPES.ACTIVE_GAME:
      handleActiveGame(data as never);
      break;
    default:
      log(`📥 Unknown message type: ${data.type}`);
  }
}
