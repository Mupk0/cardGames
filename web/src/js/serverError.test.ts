import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { setLocale } from "../i18n/i18n";

const mocks = vi.hoisted(() => ({ logout: vi.fn(), showError: vi.fn() }));
vi.mock("./logout", () => ({ logout: mocks.logout }));
vi.mock("./notifications", () => ({ showError: mocks.showError, showWarning: vi.fn() }));
vi.mock("./websocket", () => ({ connectWebSocket: vi.fn() }));

import { handleError } from "./lobby";
import { serverErrorText } from "./serverError";

beforeEach(() => {
  mocks.logout.mockReset();
  mocks.showError.mockReset();
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => undefined });
  vi.stubGlobal("document", {
    documentElement: {},
    getElementById: () => null,
    querySelector: () => null,
    querySelectorAll: () => [],
  });
});

afterEach(() => {
  setLocale("en");
  vi.unstubAllGlobals();
});

describe("serverErrorText", () => {
  const error = { code: "card_cannot_beat", message: "raw", params: { card: "7H", attack_card: "KS" } };

  it("uses the current language", () => {
    expect(serverErrorText(error)).toBe("7H cannot beat KS.");
    setLocale("ru");
    expect(serverErrorText(error)).toBe("Карта 7H не бьёт KS.");
  });

  it("falls back to the text of the server for an unknown code", () => {
    expect(serverErrorText({ code: "from_the_future", message: "raw" })).toBe("raw");
    expect(serverErrorText({})).toBe("An unexpected error occurred. Please try again.");
  });
});

describe("handleError", () => {
  it("shows a rejected move without ending the session", () => {
    handleError({ code: "no_active_game", message: "Player not found in game" });
    expect(mocks.showError).toHaveBeenCalledWith("You have no active game.");
    expect(mocks.logout).not.toHaveBeenCalled();
  });

  it("leaves an expired access token to the reconnection", () => {
    handleError({ code: "session_expired", message: "Your session has expired. Please log in again." });
    expect(mocks.showError).not.toHaveBeenCalled();
    expect(mocks.logout).not.toHaveBeenCalled();
  });

  it("logs out if the account does not exist", () => {
    handleError({ code: "account_not_found", message: "user not found" });
    expect(mocks.logout).toHaveBeenCalledWith(true);
    expect(mocks.showError).not.toHaveBeenCalled(); // the logout has its own message
  });
});
