import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { closeGamePage, gameNote, initGameChoice, openGame, renderGameChoice } from "./gameChoice";
import { currentScreen, resetState, setGame, setState, state } from "./state";
import { showGameResult } from "./gameUi/gameResult";
import type { ServerTableState } from "../gameTypes";
import { playAgain } from "./lobby";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));
vi.mock("./cards", () => ({ createCardElement: () => ({ setAttribute: () => {} }) }));
vi.mock("./websocket", () => ({ connectWebSocket: vi.fn() }));

const saved = new Map<string, string>();
let popstate: (event: { state: unknown }) => void;
beforeEach(() => {
  resetState();
  saved.clear();
  vi.stubGlobal("localStorage", { getItem: (k: string) => saved.get(k) ?? null, setItem: (k: string, v: string) => saved.set(k, v) });
  const element = () => ({ dataset: {}, addEventListener: () => {}, append: () => {} });
  vi.stubGlobal("history", { state: null, back: vi.fn(), pushState: vi.fn() });
  vi.stubGlobal("addEventListener", (_: string, listener: typeof popstate) => (popstate = listener));
  vi.stubGlobal("window", globalThis);
  vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null, createElement: element });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

it("remembers the choice", () => {
  openGame("twenty_one");
  expect(state.gamePage).toBe(true);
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
  expect(state.gamePage).toBe(true); // where a cancelled search ends
  setGame({ kind: "twenty_one", finished: true, watching: false });
  playAgain();
  expect(state.chosenKind).toBe("twenty_one");
});

it("returns from a watched game to the search that has gone on", () => {
  setState({ playerId: "me", isSearchingForGame: true });
  setGame({ gameId: "1", open: true, finished: true, watching: true });
  showGameResult({ finished: true, players: [] } as unknown as ServerTableState);
  playAgain();
  expect(currentScreen(state)).toBe("searching");
});

it("begins the next game with the bot at once after a game with it", () => {
  const send = vi.fn();
  vi.stubGlobal("WebSocket", { OPEN: 1 });
  setState({ playerId: "me", socket: { readyState: 1, send } as unknown as WebSocket });
  setGame({ kind: "uno", finished: true, players: [{ id: "me", username: "me" }, { id: "bot", username: "Bot", bot: true }] });
  playAgain();
  expect(send.mock.calls).toEqual([['{"type":"accept_bot","kind":"uno"}']]);
  expect(state).toMatchObject({ startingGame: true, isSearchingForGame: false });
});

it("opens and closes the page of the game with the buttons of the browser", () => {
  initGameChoice();
  expect(state.gamePage).toBe(false);
  popstate({ state: { gamePage: true } });
  expect(state.gamePage).toBe(true);
  popstate({ state: null });
  expect(state.gamePage).toBe(false);
});

it("keeps the page of the game after a reload, and goes back in the history to close it", () => {
  vi.stubGlobal("history", { state: { gamePage: true }, back: vi.fn() });
  initGameChoice();
  expect(state.gamePage).toBe(true);
  closeGamePage();
  expect(history.back).toHaveBeenCalledOnce();
});

it("deals the cards every time the page of the game appears, but not while it stays", () => {
  const add = vi.fn();
  const fan = { classList: { add, toggle: () => {} }, replaceChildren: () => {} };
  vi.stubGlobal("document", { getElementById: (id: string) => (id === "lobbyFan" ? fan : null), querySelectorAll: () => [] });
  renderGameChoice(true); // the list of games
  expect(add).not.toHaveBeenCalled();
  setState({ gamePage: true });
  renderGameChoice(true);
  renderGameChoice(true);
  expect(add).toHaveBeenCalledExactlyOnceWith("lobby-fan--deal");
  renderGameChoice(false); // a search
  renderGameChoice(true);
  expect(add).toHaveBeenCalledTimes(2);
});

it("shows the rating in every game", () => {
  setState({ ratings: [{ kind: "durak", rating: 1540, wins: 3, losses: 1 }] });
  expect(gameNote("durak")).toMatch(/1540$/);
  expect(gameNote("twenty_one")).toMatch(/1500$/);
});
