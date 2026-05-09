/**
 * WebSocket wire codec — single swap point for JSON vs generated codecs (e.g. protobuf).
 * Message contract: docs/websocket_messages.md
 *
 * Vite resolves `@wsproto` → this module (see vite.config.ts / tsconfig.json).
 */

import type { ClientJSONMessage } from "../wsConstants";
import { coerceWebSocketFrameBody, parseServerWebSocketPayload } from "../js/wsMessageParse";
import type { ParseServerWsResult } from "../js/wsMessageParse";

export type { ParseServerWsResult, ParseServerWsFailureReason } from "../js/wsMessageParse";

/** Serialize a client → server message for the current wire format (UTF-8 text JSON). */
export function encodeClientMessage(message: ClientJSONMessage): string {
  return JSON.stringify(message);
}

/** Parse an incoming server text frame body (same coercion as browser MessageEvent.data). */
export function decodeServerWebSocketFrame(eventData: unknown): ParseServerWsResult {
  return parseServerWebSocketPayload(coerceWebSocketFrameBody(eventData));
}
