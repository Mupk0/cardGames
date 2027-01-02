import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { initTableColor } from "./tableColor";

let saved: Map<string, string>;
let root: { dataset: { table?: string } };
let buttons: { dataset: { tableColor: string }; pressed?: string; click?: () => void }[];

beforeEach(() => {
  saved = new Map();
  root = { dataset: {} };
  buttons = ["green", "red", "blue", "yellow"].map((tableColor) => ({
    dataset: { tableColor },
    setAttribute(_: string, value: string) { this.pressed = value; },
    addEventListener(_: string, listener: () => void) { this.click = listener; },
  }) as (typeof buttons)[number]);
  vi.stubGlobal("localStorage", { getItem: (k: string) => saved.get(k) ?? null, setItem: (k: string, v: string) => saved.set(k, v) });
  vi.stubGlobal("document", { documentElement: root, querySelectorAll: () => buttons });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

const pressed = () => buttons.filter((b) => b.pressed === "true").map((b) => b.dataset.tableColor);

it("is green until the player chooses another colour, and remembers that", () => {
  initTableColor();
  expect(root.dataset.table).toBe("green");
  expect(pressed()).toEqual(["green"]);
  buttons[2].click?.();
  expect(root.dataset.table).toBe("blue");
  expect(pressed()).toEqual(["blue"]);
  root.dataset = {}; // the page is loaded again
  initTableColor();
  expect(root.dataset.table).toBe("blue");
});

it("does not take a colour that the page does not have", () => {
  saved.set("cardsgo_table_color", "pink");
  initTableColor();
  expect(root.dataset.table).toBe("green");
});
