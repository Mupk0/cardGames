import { describe, expect, it } from "vitest";
import en from "../locales/en.json";
import ru from "../locales/ru.json";

const sources = import.meta.glob<string>(["../**/*.ts", "!../**/*.test.ts"], {
  query: "?raw",
  import: "default",
  eager: true,
});

describe("journal on the page", () => {
  it("shows only translated texts", () => {
    expect(Object.keys(sources).length).toBeGreaterThan(20);
    const untranslated = Object.entries(sources).flatMap(([file, code]) =>
      [...code.matchAll(/(?<![\w.])log\(\s*["'`].*/g)].map((m) => `${file}: ${m[0]}`)
    );
    expect(untranslated).toEqual([]); // details for developers belong in console.debug
  });

  it("uses existing keys", () => {
    const used = Object.values(sources).flatMap((code) => [...code.matchAll(/"(journal\.\w+)"/g)].map((m) => m[1]));
    const defined = Object.keys(en).filter((key) => key.startsWith("journal."));
    expect([...new Set(used)].sort()).toEqual(defined.sort());
  });

  it("has the same texts and parameters in both languages", () => {
    expect(Object.keys(ru).sort()).toEqual(Object.keys(en).sort());
    const params = (text: string) => (text.match(/{{\w+}}/g) ?? []).sort();
    for (const [key, text] of Object.entries(en)) {
      expect(params((ru as Record<string, string>)[key]), key).toEqual(params(text));
    }
  });
});
