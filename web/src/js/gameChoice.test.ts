import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { chooseGame, initGameChoice } from "./gameChoice";
import { resetState, setGame, state } from "./state";
import { playAgain } from "./lobby";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));
vi.mock("./websocket", () => ({ connectWebSocket: vi.fn() }));

const saved = new Map<string, string>();
beforeEach(() => {
  resetState();
  saved.clear();
  vi.stubGlobal("localStorage", { getItem: (k: string) => saved.get(k) ?? null, setItem: (k: string, v: string) => saved.set(k, v) });
  const element = () => ({ dataset: {}, addEventListener: () => {} });
  vi.stubGlobal("document", { getElementById: () => null, createElement: element });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

it("remembers the choice", () => {
  chooseGame("twenty_one");
  expect(state.chosenKind).toBe("twenty_one");
  resetState();
  initGameChoice();
  expect(state.chosenKind).toBe("twenty_one");
});

it("does not take a game that the page does not have", () => {
  saved.set("cardsgo_game", "chess");
  initGameChoice();
  expect(state.chosenKind).toBe("durak");
});

it("offers the game that has just been played, but not the one that has been watched", () => {
  setGame({ kind: "twenty_one", finished: true, watching: true });
  playAgain();
  expect(state.chosenKind).toBe("durak");
  setGame({ kind: "twenty_one", finished: true, watching: false });
  playAgain();
  expect(state.chosenKind).toBe("twenty_one");
});
