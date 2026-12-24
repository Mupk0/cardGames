import { beforeEach, describe, expect, it, vi } from "vitest";

const renderGame = vi.hoisted(() => vi.fn());
vi.mock("./render", () => ({ renderGame }));
vi.mock("./game", () => ({ playCard: vi.fn() }));
vi.stubGlobal("WebSocket", class {});

const { showDefence } = await import("./dragDrop");
const { state } = await import("./state");

describe("showDefence", () => {
  beforeEach(() => {
    renderGame.mockClear();
    state.gameState.hand = ["7S", "8D"];
    state.gameState.tableCards = { "6S": "", "6C": "" };
  });

  it("moves the card from the hand to the table", () => {
    showDefence("6S", "7S");
    expect(state.gameState.tableCards).toEqual({ "6S": "7S", "6C": "" });
    expect(state.gameState.hand).toEqual(["8D"]);
    expect(renderGame).toHaveBeenCalledOnce();
  });

  it("does not bring back cards after the server has cleared the table", () => {
    state.gameState.hand = ["8D", "3C"];
    state.gameState.tableCards = {};
    showDefence("6S", "7S");
    expect(state.gameState.tableCards).toEqual({});
    expect(state.gameState.hand).toEqual(["8D", "3C"]);
    expect(renderGame).not.toHaveBeenCalled();
  });
});
