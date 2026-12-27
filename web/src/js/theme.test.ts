import { readFileSync } from "node:fs";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { initTheme, setTheme, themeChoice } from "./theme";

let saved: Record<string, string>;
let systemLight: boolean;
let systemChanged: () => void;
let root: { dataset: Record<string, string> };
const setBar = vi.fn();

beforeEach(() => {
  saved = {};
  systemLight = false;
  root = { dataset: {} };
  const matchMedia = () => ({
    matches: systemLight,
    addEventListener: (_: string, handler: () => void) => (systemChanged = handler),
  });
  vi.stubGlobal("matchMedia", matchMedia);
  vi.stubGlobal("window", { matchMedia });
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => saved[key] ?? null,
    setItem: (key: string, value: string) => (saved[key] = value),
  });
  vi.stubGlobal("document", {
    documentElement: root,
    querySelector: () => ({ setAttribute: setBar }),
    querySelectorAll: () => [],
  });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

it("is dark until the player chooses another theme", () => {
  systemLight = true;
  initTheme();
  expect(themeChoice()).toBe("dark");
  expect(root.dataset.theme).toBe("dark");
  setTheme("system");
  expect(root.dataset.theme).toBe("light");
  systemLight = false;
  systemChanged();
  expect(root.dataset.theme).toBe("dark");
  setTheme("light");
  systemChanged();
  expect(root.dataset.theme).toBe("light");
});

it("takes an unknown saved value for no choice", () => {
  saved.cardsgo_theme = "purple";
  expect(themeChoice()).toBe("dark");
});

it("the early script chooses the same theme", () => {
  const early = new Function(readFileSync(new URL("../../public/theme.js", import.meta.url), "utf8"));
  for (const choice of [null, "system", "light", "dark"] as const) {
    for (systemLight of [true, false]) {
      saved = {};
      if (choice) setTheme(choice);
      else initTheme();
      const theme = root.dataset.theme;
      root.dataset.theme = "";
      early();
      expect(root.dataset.theme, `${choice}, light system: ${systemLight}`).toBe(theme);
    }
  }
});

it("colours the bars of the browser as the page", () => {
  const css = readFileSync(new URL("../styles.css", import.meta.url), "utf8");
  const pages = [...css.matchAll(/--color-bg-primary: (#\w+);/g)].map((m) => m[1]);
  setTheme("dark");
  expect(setBar).toHaveBeenLastCalledWith("content", pages[0]);
  setTheme("light");
  expect(setBar).toHaveBeenLastCalledWith("content", pages[1]);
});
