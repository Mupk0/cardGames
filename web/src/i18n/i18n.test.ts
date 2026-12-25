import { expect, it } from "vitest";
import { browserLocale } from "./i18n";

it("chooses the first language of the browser that the game speaks", () => {
  expect(browserLocale(["ru-RU", "ru", "en-US"])).toBe("ru");
  expect(browserLocale(["de-DE", "RU"])).toBe("ru");
  expect(browserLocale(["en-GB", "ru"])).toBe("en");
  expect(browserLocale(["de"])).toBe("en");
  expect(browserLocale([])).toBe("en");
});
