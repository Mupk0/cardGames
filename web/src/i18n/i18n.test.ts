import { expect, it, vi } from "vitest";
import { browserLocale, cardCount, setLocale } from "./i18n";

it("chooses the first language of the browser that the game speaks", () => {
  expect(browserLocale(["ru-RU", "ru", "en-US"])).toBe("ru");
  expect(browserLocale(["de-DE", "RU"])).toBe("ru");
  expect(browserLocale(["en-GB", "ru"])).toBe("en");
  expect(browserLocale(["de"])).toBe("en");
  expect(browserLocale([])).toBe("en");
});

it("puts the word after a number of cards in the right form", () => {
  vi.stubGlobal("localStorage", { setItem: () => {} });
  vi.stubGlobal("document", { documentElement: {}, querySelectorAll: () => [], querySelector: () => null });
  setLocale("ru");
  expect([0, 1, 2, 4, 5, 6, 11, 12, 21, 22, 36].map(cardCount)).toEqual([
    "0 карт", "1 карта", "2 карты", "4 карты", "5 карт", "6 карт", "11 карт", "12 карт", "21 карта", "22 карты", "36 карт",
  ]);
  setLocale("en");
  expect([0, 1, 2, 21].map(cardCount)).toEqual(["0 cards", "1 card", "2 cards", "21 cards"]);
  vi.unstubAllGlobals();
});
