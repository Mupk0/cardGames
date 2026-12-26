import { describe, expect, it, vi } from "vitest";
import { lobbyText } from "./view";

vi.mock("../i18n/i18n", () => ({ t: (key: string, params: { n: number }) => `${key} ${params?.n}`, tc: () => "", tPhase: () => "" }));

describe("lobbyText", () => {
  it.each([
    [{ online: 3, searching: 0 }, "lobby.onlineTotal 3"],
    [{ online: 3, searching: 2 }, "lobby.searching 2"],
    [{ online: 0, searching: 0 }, ""],
    [null, ""],
  ])("%j", (lobby, text) => {
    expect(lobbyText(lobby)).toBe(text);
  });
});
