import { SERVER_MESSAGE_TYPES } from "../wsConstants";

export type ParseServerWsFailureReason =
  | "invalid_json"
  | "not_object"
  | "missing_type";

export type ParseServerWsResult =
  | { ok: true; data: Record<string, unknown> & { type: string } }
  | { ok: false; reason: ParseServerWsFailureReason };

/**
 * Parse and validate a server WebSocket text frame body (JSON).
 * Keeps `JSON.parse` + shape checks out of `websocket.ts` for unit testing.
 */
export function parseServerWebSocketPayload(raw: string): ParseServerWsResult {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return { ok: false, reason: "invalid_json" };
  }
  if (parsed === null || typeof parsed !== "object" || Array.isArray(parsed)) {
    return { ok: false, reason: "not_object" };
  }
  const obj = parsed as Record<string, unknown>;
  const type = obj.type;
  if (typeof type !== "string" || type.length === 0) {
    return { ok: false, reason: "missing_type" };
  }
  return { ok: true, data: obj as Record<string, unknown> & { type: string } };
}

/**
 * Same coercion as `websocket.ts` `onmessage` before JSON parse (`String(event.data)`).
 */
export function coerceWebSocketFrameBody(data: unknown): string {
  return String(data);
}

/** Normalize + parse an incoming text frame body (testable mirror of the WS handler). */
export function parseIncomingWebSocketFrame(data: unknown): ParseServerWsResult {
  return parseServerWebSocketPayload(coerceWebSocketFrameBody(data));
}

export type ServerMessageRoute =
  | keyof typeof SERVER_MESSAGE_TYPES
  | "unknown";

/** Maps wire `type` string to the constant bucket used in `websocket.ts` switch. */
export function resolveServerMessageRoute(type: string): ServerMessageRoute {
  const entries = Object.entries(SERVER_MESSAGE_TYPES) as [
    keyof typeof SERVER_MESSAGE_TYPES,
    string,
  ][];
  for (const [key, value] of entries) {
    if (value === type) {
      return key;
    }
  }
  return "unknown";
}
