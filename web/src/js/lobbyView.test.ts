import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { formatWait, showSearching } from "./lobbyView";

let time: { textContent: string };
beforeEach(() => {
  vi.useFakeTimers();
  time = { textContent: "" };
  vi.stubGlobal("document", { getElementById: (id: string) => (id === "searchTime" ? time : null) });
});
afterEach(() => {
  showSearching(false);
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("formats the waiting time", () => {
  expect([0, 9_999, 65_000, 600_000].map(formatWait)).toEqual(["0:00", "0:09", "1:05", "10:00"]);
});

it("counts from the beginning of each search", () => {
  showSearching(true);
  vi.advanceTimersByTime(14_000);
  showSearching(true); // the same search
  expect(time.textContent).toBe("0:14");
  showSearching(false);
  vi.advanceTimersByTime(5_000);
  expect(time.textContent).toBe("0:14");
  showSearching(true);
  expect(time.textContent).toBe("0:00");
});
