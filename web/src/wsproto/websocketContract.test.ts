/**
 * Contract tests aligned with docs/websocket_messages.md (client ↔ server JSON WS).
 * Full game_state field set lives in docs/API.md; here we only assert wire shape + decode.
 */

import { describe, expect, it } from "vitest";
import { CLIENT_MESSAGE_TYPES, SERVER_MESSAGE_TYPES } from "../wsConstants";
import type { ClientJSONMessage } from "../wsConstants";
import { decodeServerWebSocketFrame, encodeClientMessage } from "./index";

/** Rank + suit per doc: 2–9, 10, J, Q, K, A and S, H, D, C. */
const CARD_WIRE_RE = /^(?:[2-9]|10|J|Q|K|A)[SHDC]$/;

function keys(obj: Record<string, unknown>): string[] {
  return Object.keys(obj).sort();
}

function roundTripClient(msg: ClientJSONMessage): Record<string, unknown> {
  const raw = encodeClientMessage(msg);
  const parsed = JSON.parse(raw) as Record<string, unknown>;
  expect(typeof raw).toBe("string");
  expect(parsed).toEqual(JSON.parse(JSON.stringify(msg)));
  return parsed;
}

describe("websocket_messages.md — client → server", () => {
  it("set_ready: only type and ready", () => {
    const a = roundTripClient({ type: CLIENT_MESSAGE_TYPES.SET_READY, ready: true });
    expect(keys(a)).toEqual(["ready", "type"]);
    expect(a.type).toBe("set_ready");
    const b = roundTripClient({ type: CLIENT_MESSAGE_TYPES.SET_READY, ready: "false" });
    expect(b.ready).toBe("false");
  });

  it("play_card: type and card; optional keys when present", () => {
    const minimal = roundTripClient({
      type: CLIENT_MESSAGE_TYPES.PLAY_CARD,
      card: "AS",
    });
    expect(keys(minimal)).toEqual(["card", "type"]);
    expect(CARD_WIRE_RE.test(String(minimal.card))).toBe(true);

    const full = roundTripClient({
      type: CLIENT_MESSAGE_TYPES.PLAY_CARD,
      card: "10H",
      card_index: 0,
      defending_card: "KD",
      attack_card: "7C",
    });
    expect(keys(full)).toEqual(["attack_card", "card", "card_index", "defending_card", "type"]);
    expect(CARD_WIRE_RE.test(String(full.card))).toBe(true);
    expect(CARD_WIRE_RE.test(String(full.defending_card))).toBe(true);
    expect(CARD_WIRE_RE.test(String(full.attack_card))).toBe(true);
  });

  it("unselect_card: type and card", () => {
    const o = roundTripClient({ type: CLIENT_MESSAGE_TYPES.UNSELECT_CARD, card: "10H" });
    expect(o).toEqual({ type: "unselect_card", card: "10H" });
  });

  it("accept_invite: type and code", () => {
    const o = roundTripClient({ type: CLIENT_MESSAGE_TYPES.ACCEPT_INVITE, code: "ABC" });
    expect(o).toEqual({ type: "accept_invite", code: "ABC" });
  });

  it("end_turn, give_up, pickup, create_invite, cancel_invite, offer_rematch, decline_rematch, leave_lobby, get_user_info, get_active_game: only type", () => {
    const onlyType: ClientJSONMessage[] = [
      { type: CLIENT_MESSAGE_TYPES.END_TURN },
      { type: CLIENT_MESSAGE_TYPES.GIVE_UP },
      { type: CLIENT_MESSAGE_TYPES.PICKUP },
      { type: CLIENT_MESSAGE_TYPES.CREATE_INVITE },
      { type: CLIENT_MESSAGE_TYPES.CANCEL_INVITE },
      { type: CLIENT_MESSAGE_TYPES.OFFER_REMATCH },
      { type: CLIENT_MESSAGE_TYPES.DECLINE_REMATCH },
      { type: CLIENT_MESSAGE_TYPES.LEAVE_LOBBY },
      { type: CLIENT_MESSAGE_TYPES.GET_USER_INFO },
      { type: CLIENT_MESSAGE_TYPES.GET_ACTIVE_GAME },
    ];
    for (const msg of onlyType) {
      const o = roundTripClient(msg);
      expect(keys(o)).toEqual(["type"]);
    }
  });

  it("get_game_state: type only or type + game_id", () => {
    const a = roundTripClient({ type: CLIENT_MESSAGE_TYPES.GET_GAME_STATE });
    expect(keys(a)).toEqual(["type"]);
    const b = roundTripClient({
      type: CLIENT_MESSAGE_TYPES.GET_GAME_STATE,
      game_id: "game-uuid-1",
    });
    expect(keys(b)).toEqual(["game_id", "type"]);
    expect(b.game_id).toBe("game-uuid-1");
  });
});

describe("websocket_messages.md — server → client (decode)", () => {
  it("decodes minimal frames for each documented server type", () => {
    const cases: { wire: string; expectedType: string }[] = [
      {
        wire: JSON.stringify({
          type: SERVER_MESSAGE_TYPES.GAME_STATE,
          game_id: "g1",
          hand: ["AS"],
        }),
        expectedType: "game_state",
      },
      {
        wire: JSON.stringify({
          type: SERVER_MESSAGE_TYPES.LOBBY_UPDATE,
          online: 2,
          searching: 1,
        }),
        expectedType: "lobby_update",
      },
      {
        wire: JSON.stringify({ type: SERVER_MESSAGE_TYPES.NEW_GAME, game_id: "ng" }),
        expectedType: "new_game",
      },
      {
        wire: JSON.stringify({ type: SERVER_MESSAGE_TYPES.ERROR, message: "x" }),
        expectedType: "error",
      },
      {
        wire: JSON.stringify({ type: SERVER_MESSAGE_TYPES.USER_INFO, data: { id: "u1" } }),
        expectedType: "user_info",
      },
      {
        wire: JSON.stringify({
          type: SERVER_MESSAGE_TYPES.ACTIVE_GAME,
          data: { game_id: "" },
        }),
        expectedType: "active_game",
      },
    ];
    for (const { wire, expectedType } of cases) {
      const r = decodeServerWebSocketFrame(wire);
      expect(r.ok).toBe(true);
      if (r.ok) {
        expect(r.data.type).toBe(expectedType);
      }
    }
  });
});

describe("websocket_messages.md — card wire examples", () => {
  it("matches AS, 10H, KD", () => {
    for (const c of ["AS", "10H", "KD"]) {
      expect(CARD_WIRE_RE.test(c)).toBe(true);
    }
  });
});
