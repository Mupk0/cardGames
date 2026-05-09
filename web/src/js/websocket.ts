// WebSocket module — JSON wire today; swap encode/decode via @wsproto when migrating to protobuf.

import { WS_PROTO_PLACEHOLDER } from "@wsproto";
import { gameWebSocketUrl } from "../env";
import type { LobbyPlayer, ServerGameStatePayload } from "../gameTypes";
import { SERVER_MESSAGE_TYPES } from "../wsConstants";
import type { ClientJSONMessage } from "../wsConstants";
import { logout, tryRefreshSession } from "./auth";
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
import { coerceWebSocketFrameBody, parseServerWebSocketPayload } from "./wsMessageParse";

// Keeps `@wsproto` in the bundle graph until protobuf codegen replaces the stub.
void WS_PROTO_PLACEHOLDER;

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
    connectWebSocket();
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

export function connectWebSocket(): void {
  if (!state.authToken) {
    log("⚠️ Cannot connect: no authentication token");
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

  log("🔌 Connecting to server for session management...");
  const wsUrl = gameWebSocketUrl(state.authToken);
  state.socket = new WebSocket(wsUrl);

  let connectionOpened = false;
  let connectionErrorOccurred = false;

  state.socket.onopen = () => {
    connectionOpened = true;
    log("✅ Connected to server");
    resetRetryState();
    syncConnectionBadge();
    loadUserStats();
    getActiveGame();
  };

  state.socket.onmessage = (event: MessageEvent) => {
    const raw = coerceWebSocketFrameBody(event.data);
    const parsed = parseServerWebSocketPayload(raw);
    if (!parsed.ok) {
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
    connectionErrorOccurred = true;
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
      connectWebSocket();
      return;
    }

    if (event.code === 4003) {
      log("🔒 Session ended: signed in elsewhere (4003)");
      resetRetryState();
      state.sessionExpired = true;
      handleErrorCentralized(
        new Error("You signed in from another device. This session has ended."),
        ErrorCategory.AUTHENTICATION,
        ErrorSeverity.HIGH,
        { closeCode: event.code, reason: event.reason },
        true
      );
      logout(false);
      return;
    }

    if (event.code === 4001) {
      log("🔒 Access token expired (4001) — attempting refresh");
      resetRetryState();
      void (async () => {
        const renewed = await tryRefreshSession();
        if (renewed) {
          log("✅ Session renewed via refresh token");
          state.sessionExpired = false;
          connectWebSocket();
          return;
        }
        state.sessionExpired = true;
        handleErrorCentralized(
          new Error("Session expired"),
          ErrorCategory.AUTHENTICATION,
          ErrorSeverity.HIGH,
          { closeCode: event.code, reason: event.reason },
          true
        );
        logout(true);
      })();
      return;
    }

    if ((event.code === 1006 || event.code === 1002) && !connectionOpened && connectionErrorOccurred) {
      log("🔒 Connection failed - likely unauthorized (invalid or missing token)");
      resetRetryState();
      state.sessionExpired = true;
      handleErrorCentralized(
        new Error("Authentication failed"),
        ErrorCategory.AUTHENTICATION,
        ErrorSeverity.HIGH,
        { closeCode: event.code, reason: event.reason },
        true
      );
      logout(true);
      return;
    }

    if (state.authToken && !state.sessionExpired) {
      resetRetryState();

      retryConnection(
        () => {
          if (
            state.authToken &&
            !state.sessionExpired &&
            (!state.socket || state.socket.readyState === WebSocket.CLOSED)
          ) {
            log("🔄 Attempting to reconnect...");
            connectWebSocket();
          }
        },
        () => {
          log("✅ Connection restored successfully");
        },
        (error: Error) => {
          log("❌ Failed to reconnect after all attempts");
          handleErrorCentralized(
            error,
            ErrorCategory.NETWORK,
            ErrorSeverity.HIGH,
            { action: "reconnect_exhausted" },
            true
          );
        }
      );
    }
  };
}

export function sendMessage(message: ClientJSONMessage): boolean {
  if (state.socket && state.socket.readyState === WebSocket.OPEN) {
    state.socket.send(JSON.stringify(message));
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
