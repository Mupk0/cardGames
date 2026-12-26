// WebSocket module — wire encode/decode live in @wsproto (single place to swap format).

import { handleTurnMissed, type TurnMissedMessage } from "./gameUi/missedTurns";
import { decodeServerWebSocketFrame, encodeClientMessage } from "@wsproto";
import { apiUrl, gameWebSocketUrl } from "../env";
import type { ServerGameStatePayload } from "../gameTypes";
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
  stopSearch,
  updateLobby,
} from "./lobby";
import { state } from "./state";
import { t } from "../i18n/i18n";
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
    state.socket = null;
    syncConnectionBadge();
  }
  reconnectNow();
}

interface ServerMessage {
  type: string;
  game_id?: string;
  online?: number;
  searching?: number;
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
  console.debug("🔒 No valid access token — refreshing the session");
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
        console.debug("🔄 Attempting to reconnect...");
        void connectWebSocket();
      }
    },
    () => {
      console.debug("✅ Connection restored successfully");
    },
    () => {
      log(t("journal.reconnectFailed"));
      if (state.isSearchingForGame) {
        stopSearch();
      }
    }
  );
}

export async function connectWebSocket(): Promise<void> {
  if (!state.playerId) {
    console.debug("⚠️ Cannot connect: not signed in");
    return;
  }

  if (state.socket && state.socket.readyState === WebSocket.OPEN) {
    console.debug("✅ Already connected to server");
    getActiveGame();
    loadUserStats();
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
  if (result === "unauthorized") {
    endExpiredSession();
    return;
  }
  if (result === "unavailable") {
    log(t("journal.serverUnavailable"));
    scheduleReconnect();
    return;
  }

  state.socket = new WebSocket(gameWebSocketUrl(result.ticket));

  state.socket.onopen = () => {
    log(t("journal.connected"));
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
    console.debug(`code: ${event.code} type: ${event.type} reason: ${event.reason}`);
    log(t("journal.disconnected"));
    syncConnectionBadge(); // a search goes on after reconnecting, see handleActiveGame

    if (takeReconnectAfterAccessTokenRefresh()) {
      console.debug("🔁 Reconnecting after access token refresh");
      resetRetryState();
      void connectWebSocket();
      return;
    }

    if (event.code === 4003) {
      console.debug("🔒 Session ended: logged out or signed in elsewhere (4003)");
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
      console.debug("🔒 Access token expired (4001)");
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
      updateLobby(data.online ?? 0, data.searching ?? 0);
      break;
    case SERVER_MESSAGE_TYPES.NEW_GAME:
      handleNewGame(data.game_id as string);
      break;
    case SERVER_MESSAGE_TYPES.GAME_STATE:
      // Full game_state payload from server (see docs/websocket_messages.md).
      updateGameState(data as ServerGameStatePayload);
      break;
    case SERVER_MESSAGE_TYPES.TURN_MISSED:
      handleTurnMissed(data as TurnMissedMessage);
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
      console.debug(`📥 Unknown message type: ${data.type}`);
  }
}
