import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ServerGameStatePayload } from "../../../gameTypes";

vi.stubGlobal("WebSocket", class { static OPEN = 1; });
vi.stubGlobal("localStorage", { getItem: () => null });
vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null, querySelectorAll: () => [] });

vi.mock("../../notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));

const { updateGameState } = await import("../../game");
const { resetState, setState, state } = await import("../../state");
const { forgetSentMoves } = await import("./sentMoves");
const { endTurn, playCard, unselectCard } = await import("./moves");

const sent: { type: string }[] = [];
const connect = () =>
  setState({ socket: { readyState: 1, send: (raw: string) => sent.push(JSON.parse(raw)) } as unknown as WebSocket });

/** A state of the server. */
function receive(hand: string[], table: Record<string, string>, extra: Partial<ServerGameStatePayload> = {}): void {
  updateGameState({
    game_id: "g1", hand, table_cards: table, trump_card: "6D", pending_attacks: [], pending_attacks_count: 0,
    players: [{ id: "me", hand_size: hand.length }, { id: "other", hand_size: 6 }], deck_size: 10, ...extra,
  } as ServerGameStatePayload);
}
const attacking = { attacker_id: "me", defender_id: "other", current_player: "me", phase: "attack" };
const opponentDefends = { ...attacking, current_player: "other", phase: "defend" };
const defending = { attacker_id: "other", defender_id: "me", current_player: "me", phase: "defend" };

const shown = () => {
  const { hand, durak } = state.gameState;
  return { hand, table: durak.tableCards, selected: durak.pendingAttacks };
};
const chosen = () => state.gameState.durak.pendingDefence;

describe("moves that the server has not confirmed", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    resetState();
    setState({ playerId: "me" });
    connect();
    sent.length = 0;
    return () => vi.useRealTimers();
  });

  it("cards that beat are chosen at once, and played only at the end of the turn", async () => {
    const [hand, attack] = [["7S", "7C", "KH"], { "6S": "", "6C": "" }];
    receive(hand, attack, defending);
    await playCard("7S", "6S");
    await endTurn(); // not all are beaten yet
    expect(sent.map(({ type }) => type)).toEqual(["select_defence"]);
    await playCard("7C", "6C");
    const both = { "6S": "7S", "6C": "7C" };
    expect(chosen()).toEqual(both);
    receive(hand, attack, { ...defending, pending_defence: { "6S": "7S" } }); // the answer to the first one
    expect(chosen()).toEqual(both);
    expect(shown()).toEqual({ hand, table: attack, selected: [] });

    await endTurn();
    expect(sent.at(-1)).toEqual({ type: "end_turn" });
    const beaten = { hand: ["KH"], table: both, selected: [] };
    expect(shown()).toEqual(beaten);
    expect(chosen()).toEqual({});
    receive(hand, attack, { ...defending, pending_defence: both }); // the answer to the second one
    expect(shown()).toEqual(beaten);
    receive(["KH"], both, { ...defending, pending_defence: {}, phase: "attack", current_player: "other" });
    expect(shown()).toEqual(beaten);
    expect(state.gameState.durak.sentMoves).toEqual([]);
  });

  it("a chosen card can be moved, replaced and taken back", async () => {
    receive(["7S", "7D", "KH"], { "6S": "", "6C": "" }, defending);
    await playCard("7D", "6S"); // a trump
    await playCard("7D", "6C");
    expect(chosen()).toEqual({ "6C": "7D" });
    await playCard("7S"); // there is only one place for it
    expect(chosen()).toEqual({ "6S": "7S", "6C": "7D" });
    await playCard("7D", "6S");
    expect(chosen()).toEqual({ "6S": "7D" });
    unselectCard("7D");
    expect(chosen()).toEqual({});
    receive(["7S", "7D", "KH"], { "6S": "", "6C": "" }, { ...defending, pending_defence: {} });
    expect(chosen()).toEqual({});
  });

  it("selected cards stay on the table, also when the turn has been ended before the answers", async () => {
    receive(["7S", "7C", "KH"], {}, attacking);
    await playCard("7S");
    await playCard("7C");
    receive(["7S", "7C", "KH"], {}, { ...attacking, pending_attacks: ["7S"] });
    expect(shown().selected).toEqual(["7S", "7C"]);
    await endTurn();
    const played = { hand: ["KH"], table: { "7S": "", "7C": "" }, selected: [] }; // not in the hand as well
    expect(shown()).toEqual(played);
    receive(["7S", "7C", "KH"], {}, { ...attacking, pending_attacks: ["7S", "7C"] });
    expect(shown()).toEqual(played);
    expect(state.gameState.durak.phase).toBe("defend");
    receive(["KH"], played.table, opponentDefends);
    expect(shown()).toEqual(played);
    expect(state.gameState.durak.sentMoves).toEqual([]);
  });

  it("a card taken back does not return to the table", async () => {
    receive(["7S", "KH"], {}, attacking);
    await playCard("7S");
    unselectCard("7S");
    receive(["7S", "KH"], {}, { ...attacking, pending_attacks: ["7S"] });
    expect(shown().selected).toEqual([]);
    receive(["7S", "KH"], {}, attacking);
    expect(state.gameState.durak.sentMoves).toEqual([]);
  });

  it("a card thrown in is on the table at once, or selected if the opponent has just beaten the last one", async () => {
    receive(["7S", "KH"], { "7H": "" }, opponentDefends);
    await playCard("7S");
    expect(shown()).toEqual({ hand: ["KH"], table: { "7H": "", "7S": "" }, selected: [] });
    receive(["7S", "KH"], { "7H": "8H" }, attacking);
    expect(shown()).toEqual({ hand: ["7S", "KH"], table: { "7H": "8H" }, selected: ["7S"] });
  });

  it("a refused move is forgotten, and the real state is asked for", async () => {
    receive(["7S", "KH"], { "7H": "" }, opponentDefends);
    await playCard("7S");
    forgetSentMoves();
    expect(sent.at(-1)).toEqual({ type: "get_game_state", game_id: "g1" });
    receive(["7S", "KH"], { "7H": "" }, opponentDefends);
    expect(shown()).toEqual({ hand: ["7S", "KH"], table: { "7H": "" }, selected: [] });
    sent.length = 0;
    forgetSentMoves(); // an error about something else
    expect(sent).toEqual([]);
  });

  it("a move that has become impossible is not shown", async () => {
    receive(["7S", "KH"], { "6S": "" }, defending);
    await playCard("7S", "6S");
    receive(["7S", "KH", "6S"], {}, { ...defending, phase: "attack", current_player: "other" }); // the time has run out
    expect(shown()).toEqual({ hand: ["7S", "KH", "6S"], table: {}, selected: [] });
  });

  it("moves lost with the connection are not shown", async () => {
    receive(["7S", "KH"], { "6S": "" }, defending);
    await playCard("7S", "6S");
    connect();
    receive(["7S", "KH"], { "6S": "" }, defending);
    expect(shown()).toEqual({ hand: ["7S", "KH"], table: { "6S": "" }, selected: [] });
  });
});
