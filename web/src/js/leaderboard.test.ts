import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { closeLeaderboard, hasGapBefore, type Leader, refreshLeaderboard, toggleLeaderboard } from "./leaderboard";

const get = vi.hoisted(() => vi.fn());
vi.mock("./api", () => ({ getWithToken: get }));

const leader = (place: number, me = false): Leader => ({ place, username: `p${place}`, rating: 1500, wins: 1, losses: 0, me });
const settled = () => new Promise((resolve) => setTimeout(resolve, 0));

it("marks a gap only before the player's own distant row", () => {
  const gaps = (list: Leader[]) => list.map((_, i) => hasGapBefore(list, i));
  expect(gaps([leader(1), leader(2), leader(42, true)])).toEqual([false, false, true]);
  expect(gaps([leader(1), leader(2, true), leader(3)])).toEqual([false, false, false]);
  expect(gaps([leader(1), leader(1), leader(3, true)])).toEqual([false, false, false]); // a shared place
  expect(gaps([leader(1, true)])).toEqual([false]);
});

describe("the leaderboard", () => {
  interface FakeElement { classes: Set<string>; className: string; textContent: string; children: FakeElement[] }
  let elements: Record<string, FakeElement>;
  const rows = () => elements.leaderboardRows.children;
  const texts = () => rows().map((row) => row.children.map((cell) => cell.textContent).join("|"));

  beforeEach(() => {
    elements = {};
    const create = () => {
      const classes = new Set<string>();
      const el = {
        classes, className: "", textContent: "", children: [] as FakeElement[],
        classList: { add: (c: string) => classes.add(c), toggle: (c: string, on: boolean) => (on ? classes.add(c) : classes.delete(c)) },
        setAttribute: () => {}, showModal: () => {}, close: () => {}, dataset: {},
        append: (...c: FakeElement[]) => el.children.push(...c),
        replaceChildren: (...c: FakeElement[]) => { el.children = c; },
      };
      return el;
    };
    vi.stubGlobal("document", { querySelector: () => null, querySelectorAll: () => [], getElementById: (id: string) => (elements[id] ??= create()), createElement: create });
    get.mockReset();
  });
  afterEach(() => {
    closeLeaderboard();
    vi.unstubAllGlobals();
  });

  it("shows the players and marks the own row", async () => {
    get.mockResolvedValueOnce({ players: [leader(1), leader(42, true)] });
    toggleLeaderboard();
    await settled();
    expect(get).toHaveBeenCalledWith("/api/leaderboard?kind=durak");
    expect(texts()).toEqual(["1|p1|1500|1|0", "42|p42 (you)|1500|1|0"]);
    expect(rows().map((r) => r.className)).toEqual(["", "leaderboard-me"]);
    expect(elements.podium.children).toHaveLength(2);
    expect(elements.podium.children[0].children[1].children.map((c) => c.textContent)).toEqual(["1", "p1", "1500", "1 / 0", "Wins: 1 · Losses: 0"]);
    expect(rows()[1].classes.has("leaderboard-gap")).toBe(true);
    expect(elements.leaderboardStatus.textContent).toBe("");
  });

  it("explains why the player is not in the list", async () => {
    get.mockResolvedValueOnce({ players: [leader(1)] });
    toggleLeaderboard();
    await settled();
    expect(elements.leaderboardStatus.textContent).toContain("Win or lose");
  });

  it("can be loaded again after an error", async () => {
    get.mockRejectedValueOnce(new Error("offline"));
    toggleLeaderboard();
    await settled();
    expect(elements.leaderboardStatus.textContent).toContain("Could not load");
    expect(elements.leaderboardRetryBtn.classes.has("hidden")).toBe(false);
    get.mockResolvedValueOnce({ players: [leader(1, true)] });
    refreshLeaderboard();
    await settled();
    expect(rows()).toHaveLength(1);
    expect(elements.leaderboardRetryBtn.classes.has("hidden")).toBe(true);
  });

  it("ignores a response that arrives after closing", async () => {
    get.mockResolvedValueOnce({ players: [leader(1)] });
    toggleLeaderboard();
    closeLeaderboard();
    await settled();
    expect(rows()).toHaveLength(0);
    refreshLeaderboard();
    expect(get).toHaveBeenCalledTimes(1);
  });
});
