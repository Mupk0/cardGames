import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("./game", () => ({ playCard: vi.fn() }));
vi.stubGlobal("WebSocket", class {});

const { showDefence } = await import("./dragDrop");
const { setGame, state, subscribe } = await import("./state");

const renderGame = vi.fn();
subscribe(renderGame);

describe("showDefence", () => {
  beforeEach(() => {
    setGame({ hand: ["7S", "8D"], tableCards: { "6S": "", "6C": "" } });
    renderGame.mockClear();
  });

  it("moves the card from the hand to the table", () => {
    showDefence("6S", "7S");
    expect(state.gameState.tableCards).toEqual({ "6S": "7S", "6C": "" });
    expect(state.gameState.hand).toEqual(["8D"]);
    expect(renderGame).toHaveBeenCalledOnce();
  });

  it("does not bring back cards after the server has cleared the table", () => {
    setGame({ hand: ["8D", "3C"], tableCards: {} });
    renderGame.mockClear();
    showDefence("6S", "7S");
    expect(state.gameState.tableCards).toEqual({});
    expect(state.gameState.hand).toEqual(["8D", "3C"]);
    expect(renderGame).not.toHaveBeenCalled();
  });
});
