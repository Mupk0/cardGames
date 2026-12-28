import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { handleUserInfo, renderPlayerStats } from "./playerStats";
import { resetState, setGame, setState } from "./state";

let texts: Record<string, { textContent: string }>;

beforeEach(() => {
  resetState();
  texts = {};
  vi.stubGlobal("document", { getElementById: (id: string) => (id === "log" ? null : (texts[id] ??= { textContent: "" })) });
});
afterEach(() => vi.unstubAllGlobals());

const shown = () => {
  renderPlayerStats();
  return ["userStatsGame", "userRating", "userWins", "userLosses"].map((id) => texts[id].textContent);
};

it("shows the results in the chosen game, or in the one on the table", () => {
  handleUserInfo({ data: { ratings: [{ kind: "twenty_one", rating: 1512, wins: 1, losses: 0 }] } } as Parameters<typeof handleUserInfo>[0]);
  expect(shown()).toEqual(["Durak", "1500", "0", "0"]);
  setState({ chosenKind: "twenty_one" });
  expect(shown()).toEqual(["Twenty-one", "1512", "1", "0"]);
  setGame({ open: true, kind: "durak" });
  expect(shown()[0]).toBe("Durak");
});
