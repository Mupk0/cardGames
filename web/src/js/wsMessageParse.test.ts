import { describe, expect, it } from "vitest";
import {
  coerceWebSocketFrameBody,
  parseIncomingWebSocketFrame,
  parseServerWebSocketPayload,
  resolveServerMessageRoute,
} from "./wsMessageParse";

describe("parseServerWebSocketPayload", () => {
  it("accepts a minimal object with string type", () => {
    const r = parseServerWebSocketPayload('{"type":"game_state","game_id":"g1"}');
    expect(r).toEqual({
      ok: true,
      data: { type: "game_state", game_id: "g1" },
    });
  });

  it("rejects invalid JSON", () => {
    expect(parseServerWebSocketPayload("{")).toEqual({
      ok: false,
      reason: "invalid_json",
    });
  });

  it("rejects non-object root", () => {
    expect(parseServerWebSocketPayload("[]")).toEqual({
      ok: false,
      reason: "not_object",
    });
    expect(parseServerWebSocketPayload('"hello"')).toEqual({
      ok: false,
      reason: "not_object",
    });
    expect(parseServerWebSocketPayload("null")).toEqual({
      ok: false,
      reason: "not_object",
    });
    expect(parseServerWebSocketPayload("42")).toEqual({
      ok: false,
      reason: "not_object",
    });
  });

  it("rejects missing or non-string type", () => {
    expect(parseServerWebSocketPayload("{}")).toEqual({
      ok: false,
      reason: "missing_type",
    });
    expect(parseServerWebSocketPayload('{"type":null}')).toEqual({
      ok: false,
      reason: "missing_type",
    });
    expect(parseServerWebSocketPayload('{"type":123}')).toEqual({
      ok: false,
      reason: "missing_type",
    });
    expect(parseServerWebSocketPayload('{"type":""}')).toEqual({
      ok: false,
      reason: "missing_type",
    });
  });

  it("preserves nested payload for lobby_update", () => {
    const r = parseServerWebSocketPayload(
      '{"type":"lobby_update","lobby_players":[{"id":"a"}],"lobby_players_count":1}'
    );
    expect(r.ok).toBe(true);
    if (r.ok) {
      expect(r.data.type).toBe("lobby_update");
      expect(Array.isArray(r.data.lobby_players)).toBe(true);
      expect(r.data.lobby_players_count).toBe(1);
    }
  });

  it("accepts leading/trailing whitespace in JSON (JSON.parse behavior)", () => {
    const r = parseServerWebSocketPayload('  \n{"type":"ping_custom"}  ');
    expect(r.ok).toBe(true);
    if (r.ok) {
      expect(r.data.type).toBe("ping_custom");
    }
  });

  it("preserves game_state-shaped payload fields", () => {
    const r = parseServerWebSocketPayload(
      JSON.stringify({
        type: "game_state",
        game_id: "g-1",
        hand: ["AS", "KH"],
        round: 2,
        deck_size: 10,
        current_player: "p1",
        phase: "attack",
        table_cards: { "7H": "" },
      })
    );
    expect(r.ok).toBe(true);
    if (r.ok) {
      expect(r.data.type).toBe("game_state");
      expect(r.data.game_id).toBe("g-1");
      expect(r.data.table_cards).toEqual({ "7H": "" });
    }
  });
});

describe("coerceWebSocketFrameBody", () => {
  it("matches String() for typical frame bodies", () => {
    expect(coerceWebSocketFrameBody('{"type":"x"}')).toBe('{"type":"x"}');
    expect(coerceWebSocketFrameBody(42)).toBe("42");
    expect(coerceWebSocketFrameBody(true)).toBe("true");
    expect(coerceWebSocketFrameBody(null)).toBe("null");
    expect(coerceWebSocketFrameBody(undefined)).toBe("undefined");
  });

  it("stringifies objects (invalid JSON root — parse step fails)", () => {
    expect(coerceWebSocketFrameBody({ type: "oops" })).toBe("[object Object]");
    expect(parseIncomingWebSocketFrame({ type: "oops" }).ok).toBe(false);
  });
});

describe("parseIncomingWebSocketFrame", () => {
  it("parses string data like MessageEvent.data", () => {
    const r = parseIncomingWebSocketFrame('{"type":"new_game","game_id":"abc"}');
    expect(r).toEqual({ ok: true, data: { type: "new_game", game_id: "abc" } });
  });

  it("coerces numbers to string; JSON number root is not_object", () => {
    expect(parseIncomingWebSocketFrame(123)).toEqual({
      ok: false,
      reason: "not_object",
    });
  });
});

describe("resolveServerMessageRoute", () => {
  it("maps known wire types to SERVER_MESSAGE_TYPES keys", () => {
    expect(resolveServerMessageRoute("lobby_update")).toBe("LOBBY_UPDATE");
    expect(resolveServerMessageRoute("new_game")).toBe("NEW_GAME");
    expect(resolveServerMessageRoute("game_state")).toBe("GAME_STATE");
    expect(resolveServerMessageRoute("error")).toBe("ERROR");
    expect(resolveServerMessageRoute("user_info")).toBe("USER_INFO");
    expect(resolveServerMessageRoute("active_game")).toBe("ACTIVE_GAME");
  });

  it("returns unknown for unexpected types", () => {
    expect(resolveServerMessageRoute("ping")).toBe("unknown");
    expect(resolveServerMessageRoute("")).toBe("unknown");
  });
});
