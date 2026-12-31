import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { initCardHints, toggleCardHints } from "./cardHints";
import { resetState, state } from "./state";

const pressed = vi.fn();

beforeEach(() => {
  const saved = new Map<string, string>();
  vi.stubGlobal("localStorage", { getItem: (k: string) => saved.get(k) ?? null, setItem: (k: string, v: string) => saved.set(k, v) });
  vi.stubGlobal("document", { getElementById: () => ({ setAttribute: pressed }) });
  resetState();
});
afterEach(() => {
  vi.unstubAllGlobals();
});

it("is on until the player turns it off, and remembers that", () => {
  initCardHints();
  expect(state.cardHints).toBe(true);
  toggleCardHints();
  expect(state.cardHints).toBe(false);
  resetState(); // the page is loaded again
  initCardHints();
  expect(state.cardHints).toBe(false);
  expect(pressed).toHaveBeenLastCalledWith("aria-pressed", "false");
  toggleCardHints();
  expect(state.cardHints).toBe(true);
});
