import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { closeHistory, describeGame, type HistoryGame, loadMoreHistory, refreshHistory, toggleHistory } from "./history";
import { setState } from "./state";

const refresh = vi.hoisted(() => vi.fn());
vi.mock("./tokens", () => ({ tryRefreshSession: refresh }));

const game = (change: Partial<HistoryGame> = {}): HistoryGame => ({
  game_id: "g1", finished_at: "2026-12-25T12:00:00Z", outcome: "won", finish_reason: "give_up",
  opponent: "Bob", rating_before: 1500, rating_after: 1524, ...change,
});

const page = (games: HistoryGame[], has_more = false) => ({ ok: true, status: 200, json: async () => ({ data: { games, has_more } }) });

describe("a row of the history", () => {
  it.each([
    [{}, "Won", "vs Bob · gave up", "Rating: 1524 (+24)"],
    [{ outcome: "lost", finish_reason: "cards", rating_after: 1476 }, "Lost", "vs Bob · out of cards", "Rating: 1476 (−24)"],
    [{ outcome: "draw", finish_reason: "missed_turns", rating_after: 1500 }, "Draw", "vs Bob · missed turns", "Rating: 1500 (no change)"],
    [{ finish_reason: undefined, opponent: undefined, rating_before: undefined, rating_after: undefined }, "Won", "vs Unknown", ""],
    [{ kind: "twenty_one", finish_reason: "deals" }, "Won", "Twenty-one · vs Bob · by deals", "Rating: 1524 (+24)"],
    [{ kind: "chess" }, "Won", "vs Bob · gave up", "Rating: 1524 (+24)"],
    [{ finish_reason: "something_new" }, "Won", "vs Bob", "Rating: 1524 (+24)"],
  ] as [Partial<HistoryGame>, string, string, string][])("%j", (change, outcome, details, rating) => {
    expect(describeGame(game(change))).toMatchObject({ outcome, details, rating });
    expect(describeGame(game(change)).date).toContain("2026");
  });
});

describe("loading the history", () => {
  interface FakeElement { classes: Set<string>; textContent: string; children: unknown[] }
  let elements: Record<string, FakeElement>;
  const fetchMock = vi.fn();
  const rows = () => elements.historyList.children.length;
  const settled = () => new Promise((resolve) => setTimeout(resolve, 0));

  beforeEach(() => {
    elements = {};
    const create = () => {
      const classes = new Set<string>();
      const el = {
        classes, textContent: "", children: [] as unknown[],
        classList: { toggle: (c: string, on: boolean) => (on ? classes.add(c) : classes.delete(c)) },
        setAttribute: () => {}, toggleAttribute: () => {}, showModal: () => {}, close: () => {}, dataset: {}, append: () => {},
        replaceChildren: (...c: unknown[]) => { el.children = c; },
      };
      return el;
    };
    vi.stubGlobal("document", { getElementById: (id: string) => (elements[id] ??= create()), createElement: create });
    vi.stubGlobal("fetch", fetchMock);
    fetchMock.mockReset();
    refresh.mockReset();
    setState({ authToken: "token" });
  });
  afterEach(() => {
    closeHistory();
    vi.unstubAllGlobals();
  });

  it("adds the next page after the last game", async () => {
    fetchMock.mockResolvedValueOnce(page([game(), game({ game_id: "g 2" })], true));
    toggleHistory();
    await settled();
    expect(rows()).toBe(2);
    expect(elements.historyMoreBtn.classes.has("hidden")).toBe(false);

    fetchMock.mockResolvedValueOnce(page([game({ game_id: "g3" })]));
    loadMoreHistory();
    loadMoreHistory(); // a double click
    await settled();
    expect(fetchMock.mock.calls.map((c) => c[0])).toEqual([
      expect.stringMatching(/\/api\/games$/),
      expect.stringMatching(/\/api\/games\?before=g%202$/),
    ]);
    expect(rows()).toBe(3);
    expect(elements.historyMoreBtn.classes.has("hidden")).toBe(true);
  });

  it("says that there are no games", async () => {
    fetchMock.mockResolvedValueOnce(page([]));
    toggleHistory();
    await settled();
    expect(elements.historyStatus.textContent).toContain("no finished games");
  });

  it("renews an expired session once", async () => {
    refresh.mockImplementation(async () => { setState({ authToken: "new" }); return true; });
    fetchMock.mockResolvedValueOnce({ ok: false, status: 401 }).mockResolvedValueOnce(page([game()]));
    toggleHistory();
    await settled();
    expect(rows()).toBe(1);
    expect(fetchMock.mock.calls[1][1].headers.Authorization).toBe("Bearer new");
  });

  it("can be loaded again after an error", async () => {
    fetchMock.mockRejectedValueOnce(new Error("offline"));
    toggleHistory();
    await settled();
    expect(elements.historyStatus.textContent).toContain("Could not load");
    expect(elements.historyMoreBtn.classes.has("hidden")).toBe(false);
    fetchMock.mockResolvedValueOnce(page([game()]));
    loadMoreHistory();
    await settled();
    expect(rows()).toBe(1);
    expect(elements.historyStatus.textContent).toBe("");
  });

  it("ignores a response that arrives after closing", async () => {
    fetchMock.mockResolvedValueOnce(page([game()]));
    toggleHistory();
    closeHistory();
    await settled();
    expect(rows()).toBe(0);
    refreshHistory(); // closed: nothing to refresh
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
