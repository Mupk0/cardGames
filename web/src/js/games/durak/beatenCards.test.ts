import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ServerGameStatePayload } from "../../../gameTypes";
import { updateGameState } from "../../game";
import { resetState, setState, state } from "../../state";
import { BEATEN_CARDS_MS } from "./beatenCards";

function receive(tableCards: Record<string, string>, extra: Partial<ServerGameStatePayload> = {}): void {
  updateGameState({
    table_cards: tableCards,
    pending_attacks: [],
    pending_attacks_count: 0,
    ...extra,
  } as ServerGameStatePayload);
}

describe("beaten cards", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal("localStorage", { getItem: () => null });
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null, querySelectorAll: () => [] });
    resetState();
    setState({ playerId: "me" });
    receive({ "7H": "" });
    // The server clears the table together with the last defence
    receive({}, { last_defended_pair: { attack_card: "7H", defend_card: "8H" } } as Partial<ServerGameStatePayload>);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("are shown for a while, but are not on the table", () => {
    expect(state.gameState.durak.tableCards).toEqual({});
    expect(state.gameState.durak.beatenCardsSnapshot).toEqual({ "7H": "8H" });
    receive({}); // a repeated state does not hide them
    vi.advanceTimersByTime(BEATEN_CARDS_MS - 1);
    expect(state.gameState.durak.showBeatenCards).toBe(true);
    vi.advanceTimersByTime(1);
    expect(state.gameState.durak.showBeatenCards).toBe(false);
  });

  it("are not shown again after the attacker could throw in more", () => {
    receive({ "7H": "8H" }, { phase: "attack" });
    expect(state.gameState.durak.showBeatenCards).toBe(false);
    receive({});
    expect(state.gameState.durak.showBeatenCards).toBe(false);
  });

  it("give way to a new attack, which stays on the table", () => {
    vi.advanceTimersByTime(500);
    receive({ "9S": "" });
    expect(state.gameState.durak.showBeatenCards).toBe(false);
    vi.advanceTimersByTime(BEATEN_CARDS_MS);
    expect(state.gameState.durak.tableCards).toEqual({ "9S": "" });
  });

  it("give way to the cards selected by the opponent", () => {
    receive({}, { pending_attacks_count: 1 });
    expect(state.gameState.durak.showBeatenCards).toBe(false);
  });

  it("of the next defence are shown for the full time", () => {
    vi.advanceTimersByTime(1500);
    receive({ "9S": "" });
    receive({}, { last_defended_pair: { attack_card: "9S", defend_card: "10S" } } as Partial<ServerGameStatePayload>);
    vi.advanceTimersByTime(BEATEN_CARDS_MS - 1);
    expect(state.gameState.durak.beatenCardsSnapshot).toEqual({ "9S": "10S" });
  });

  it("are not shown if the defender picks the cards up", () => {
    receive({ "9S": "" });
    receive({});
    expect(state.gameState.durak.showBeatenCards).toBe(false);
  });
});
