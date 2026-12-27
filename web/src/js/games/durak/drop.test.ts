import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "../../../locales/en.json";

vi.stubGlobal("WebSocket", class {});

const { dropProblem, showDefence } = await import("./drop");
const { setDurak } = await import("./setDurak");
const { setState, state, subscribe } = await import("../../state");

const renderGame = vi.fn();
subscribe(renderGame);

describe("showDefence", () => {
  beforeEach(() => {
    setDurak({ tableCards: { "6S": "", "6C": "" } }, { hand: ["7S", "8D"] });
    renderGame.mockClear();
  });

  it("moves the card from the hand to the table", () => {
    showDefence("6S", "7S");
    expect(state.gameState.durak.tableCards).toEqual({ "6S": "7S", "6C": "" });
    expect(state.gameState.hand).toEqual(["8D"]);
    expect(renderGame).toHaveBeenCalledOnce();
  });

  it("does not bring back cards after the server has cleared the table", () => {
    setDurak({ tableCards: {} }, { hand: ["8D", "3C"] });
    renderGame.mockClear();
    showDefence("6S", "7S");
    expect(state.gameState.durak.tableCards).toEqual({});
    expect(state.gameState.hand).toEqual(["8D", "3C"]);
    expect(renderGame).not.toHaveBeenCalled();
  });
});

describe("dropProblem", () => {
  const roles = (attackerId: string, defenderId: string, currentPlayer: string, phase: string, tableCards = {}) => {
    setState({ playerId: "me" });
    setDurak({ attackerId, defenderId, phase, tableCards, trumpSuit: "H" }, {
      hand: ["7S", "8D", "6H"], currentPlayer, finished: false, players: [{ id: "me" }, { id: "other", hand_size: 6 }],
    });
  };

  it("lets the attacker play anywhere on the table", () => {
    roles("me", "other", "me", "attack");
    expect(dropProblem("7S", null)).toBeNull();
    expect(dropProblem("KS", null)).toBe(en["drag.noCard"]);
    roles("me", "other", "other", "defend", { "6S": "" }); // throwing in
    expect(dropProblem("6H", null)).toBeNull();
    expect(dropProblem("7S", null)).toBe(en["hand.sameRankWarning"]);
  });

  it("lets the defender play only on a card that is beaten by it", () => {
    roles("other", "me", "me", "defend", { "6S": "", "9C": "10C" });
    expect(dropProblem("7S", "6S")).toBeNull();
    expect(dropProblem("8D", "6S")).toBe(en["drag.cannotBeat"]);
    expect(dropProblem("6H", "9C")).toBe(en["drag.alreadyDefended"]);
    expect(dropProblem("7S", null)).toBe(en["drag.dropOnAttack"]);
  });

  it("refuses when it is not the player's turn or the game is over", () => {
    roles("other", "me", "other", "attack");
    expect(dropProblem("7S", null)).toBe(en["drag.notYourTurn"]);
    roles("me", "other", "me", "attack");
    setDurak({}, { finished: true });
    expect(dropProblem("7S", null)).toBe(en["drag.gameFinished"]);
  });
});
