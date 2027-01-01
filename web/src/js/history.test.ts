import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { closeHistory, describeGame, type HistoryGame, loadMoreHistory, openGameHistory, openHistory, refreshHistory, showGameList } from "./history";
import { setState } from "./state";

const refresh = vi.hoisted(() => vi.fn());
vi.mock("./tokens", async (original) => ({ ...(await original<object>()), tryRefreshSession: refresh }));

const game = (change: Partial<HistoryGame> = {}): HistoryGame => ({
  game_id: "g1", finished_at: "2026-12-25T12:00:00Z", outcome: "won", finish_reason: "give_up",
  opponent: "Bob", rating_before: 1500, rating_after: 1524, ...change,
});

const page = (games: HistoryGame[], has_more = false) => ({ ok: true, status: 200, json: async () => ({ data: { games, has_more } }) });

describe("a row of the history", () => {
  it.each([
    [{}, "Won · Bob", " · gave up", "+24", "Rating: 1524"],
    [{ outcome: "lost", finish_reason: "cards", rating_after: 1476 }, "Lost · Bob", " · out of cards", "−24", "Rating: 1476"],
    [{ outcome: "draw", finish_reason: "missed_turns", rating_after: 1500 }, "Draw · Bob", " · missed turns", "0", "Rating: 1500"],
    [{ finish_reason: undefined, opponent: undefined, rating_before: undefined, rating_after: undefined }, "Won · Unknown", "", "", "no rating"],
    [{ finish_reason: "deals" }, "Won · Bob", " · by deals", "+24", "Rating: 1524"],
    [{ finish_reason: "something_new" }, "Won · Bob", "", "+24", "Rating: 1524"],
  ] as [Partial<HistoryGame>, string, string, string, string][])("%j", (row, outcome, reason, change, rating) => {
    const texts = describeGame(game(row));
    expect(texts).toMatchObject({ outcome, change, rating });
    expect(texts.details).toMatch(new RegExp(`2026[^·]*${reason}$`));
  });
});

describe("loading the history", () => {
  interface FakeElement { classes: Set<string>; textContent: string; children: unknown[] }
  let elements: Record<string, FakeElement>;
  let wide: boolean;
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
        setAttribute: () => {}, toggleAttribute: () => {}, showModal: () => {}, close: () => {}, focus: () => {}, dataset: {}, append: () => {},
        replaceChildren: (...c: unknown[]) => { el.children = c; },
      };
      return el;
    };
    vi.stubGlobal("document", { getElementById: (id: string) => (elements[id] ??= create()), querySelector: () => null, querySelectorAll: () => [], createElement: create });
    vi.stubGlobal("matchMedia", () => ({ matches: wide }));
    wide = false;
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
    openHistory();
    openGameHistory("uno");
    await settled();
    expect(rows()).toBe(2);
    expect(elements.historyMoreBtn.classes.has("hidden")).toBe(false);

    fetchMock.mockResolvedValueOnce(page([game({ game_id: "g3" })]));
    loadMoreHistory();
    loadMoreHistory(); // a double click
    await settled();
    expect(fetchMock.mock.calls.map((c) => c[0])).toEqual([
      expect.stringMatching(/\/api\/games\?kind=uno$/),
      expect.stringMatching(/\/api\/games\?kind=uno&before=g%202$/),
    ]);
    expect(rows()).toBe(3);
    expect(elements.historyMoreBtn.classes.has("hidden")).toBe(true);
  });

  it("begins with the list of games and leads back to it", async () => {
    setState({ ratings: [{ kind: "uno", rating: 1512, wins: 1, losses: 0 }] });
    const picked = () => elements.historyColumns.classes.has("split--picked");
    openHistory();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(picked()).toBe(false);

    fetchMock.mockResolvedValueOnce(page([game()]));
    openGameHistory("uno");
    await settled();
    expect(picked()).toBe(true);
    expect(elements.historyName.textContent).toBe("Uno");
    expect(elements.historyRating.textContent).toBe("1512");
    expect(elements.historyRecord.textContent).toBe("Wins: 1 · Losses: 0");

    showGameList();
    expect(rows()).toBe(0);
    expect(picked()).toBe(false);
    refreshHistory(); // no game is open: nothing to refresh
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("opens the chosen game at once on a wide window", async () => {
    wide = true;
    fetchMock.mockResolvedValueOnce(page([game()]));
    openHistory();
    await settled();
    expect(elements.historyName.textContent).toBe("Durak");
    expect(rows()).toBe(1);
  });

  it("says that there are no games", async () => {
    fetchMock.mockResolvedValueOnce(page([]));
    openHistory();
    openGameHistory("uno");
    await settled();
    expect(elements.historyStatus.textContent).toContain("no finished games");
  });

  it("renews an expired session once", async () => {
    refresh.mockImplementation(async () => { setState({ authToken: "new" }); return true; });
    fetchMock.mockResolvedValueOnce({ ok: false, status: 401 }).mockResolvedValueOnce(page([game()]));
    openHistory();
    openGameHistory("uno");
    await settled();
    expect(rows()).toBe(1);
    expect(fetchMock.mock.calls[1][1].headers.Authorization).toBe("Bearer new");
  });

  it("can be loaded again after an error", async () => {
    fetchMock.mockRejectedValueOnce(new Error("offline"));
    openHistory();
    openGameHistory("uno");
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
    openHistory();
    openGameHistory("uno");
    closeHistory();
    await settled();
    expect(rows()).toBe(0);
    refreshHistory(); // closed: nothing to refresh
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
