import { describe, expect, it } from "vitest";
import { parseServerWebSocketPayload, resolveServerMessageRoute } from "./wsMessageParse";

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
