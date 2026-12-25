import { afterEach, describe, expect, it, vi } from "vitest";
import { patchLobbySearchStatus } from "./patchLobbySearch";

vi.mock("../../i18n/i18n", () => ({ t: (key: string, params: { n: number }) => `${key} ${params.n}` }));

describe("patchLobbySearchStatus", () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    [3, 0, "lobby.onlineTotal 3"],
    [3, 2, "lobby.searching 2"],
    [0, 0, ""],
  ])("%i online, %i searching", (online, searching, text) => {
    const status = { textContent: "old" };
    vi.stubGlobal("document", { getElementById: (id: string) => (id === "searchStatus" ? status : null) });
    patchLobbySearchStatus(online, searching);
    expect(status.textContent).toBe(text);
  });
});
