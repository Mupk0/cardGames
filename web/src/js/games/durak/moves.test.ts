import { beforeEach, describe, expect, it, vi } from "vitest";

vi.stubGlobal("WebSocket", class {});

const { showDefence } = await import("./moves");
const { setDurak } = await import("./setDurak");
const { state, subscribe } = await import("../../state");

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
