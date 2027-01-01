import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { handleUserInfo, renderPlayerStats } from "./playerStats";
import { resetState } from "./state";

interface FakeElement { textContent: string; dataset: Record<string, string>; children: FakeElement[] }
let rows: FakeElement[];

beforeEach(() => {
  resetState();
  rows = [];
  const createElement = () => {
    const el = { textContent: "", dataset: {}, children: [] as FakeElement[], addEventListener: () => {}, append: (...parts: FakeElement[]) => el.children.push(...parts) };
    return el;
  };
  const list = { replaceChildren: (...children: FakeElement[]) => (rows = children) };
  vi.stubGlobal("document", { querySelectorAll: () => [], createElement, getElementById: (id: string) => (id === "userStatsRows" ? { ...list, classList: { toggle: () => {} } } : null) });
});
afterEach(() => vi.unstubAllGlobals());

it("shows the results in every game, also in one that the player has not played", () => {
  handleUserInfo({ data: { ratings: [{ kind: "twenty_one", rating: 1512, wins: 1, losses: 0 }] } } as Parameters<typeof handleUserInfo>[0]);
  renderPlayerStats();
  expect(rows.map((row) => row.children[0].children.map((part) => part.textContent))).toEqual([
    ["Durak", "1500", "Wins: 0 · Losses: 0"],
    ["21", "1512", "Wins: 1 · Losses: 0"],
    ["Uno", "1500", "Wins: 0 · Losses: 0"],
    ["Poker", "1500", "Wins: 0 · Losses: 0"],
  ]);
});
