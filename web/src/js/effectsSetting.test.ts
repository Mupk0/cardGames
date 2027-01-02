import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { effectsAllowed, initEffects, toggleEffects } from "./effectsSetting";

const pressed = vi.fn();
let lessMotion = false;

beforeEach(() => {
  const saved = new Map<string, string>();
  lessMotion = false;
  vi.stubGlobal("localStorage", { getItem: (k: string) => saved.get(k) ?? null, setItem: (k: string, v: string) => saved.set(k, v) });
  vi.stubGlobal("document", { hidden: false, getElementById: () => ({ setAttribute: pressed }) });
  vi.stubGlobal("matchMedia", () => ({ matches: lessMotion }));
});
afterEach(() => {
  vi.unstubAllGlobals();
});

it("is on until the player turns it off, and remembers that", () => {
  initEffects();
  expect(effectsAllowed()).toBe(true);
  toggleEffects();
  expect(effectsAllowed()).toBe(false);
  initEffects(); // the page is loaded again
  expect(effectsAllowed()).toBe(false);
  expect(pressed).toHaveBeenLastCalledWith("aria-pressed", "false");
  toggleEffects();
  expect(effectsAllowed()).toBe(true);
});

it("gives way to the setting of the system", () => {
  initEffects();
  lessMotion = true;
  expect(effectsAllowed()).toBe(false);
});
