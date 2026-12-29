import { describe, expect, it, vi } from "vitest";
import { lobbyText } from "./view";

vi.mock("../i18n/i18n", () => ({ t: (key: string, params: { n: number }) => `${key} ${params?.n}`, cardCount: () => "", tPhase: () => "" }));

describe("lobbyText", () => {
  it.each([
    [{ searching: { durak: 0, twenty_one: 1 } }, ""],
    [{ searching: { durak: 2, twenty_one: 1 } }, "lobby.searching 2"],
    [{ searching: {} }, ""],
    [null, ""],
  ])("%j", (lobby, text) => {
    expect(lobbyText(lobby as Parameters<typeof lobbyText>[0], "durak")).toBe(text);
  });
});
