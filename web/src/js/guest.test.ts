import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { gameNote } from "./gameChoice";
import { renderGuest, shownName } from "./guest";
import { emptyGameState, resetState, session, setState, state } from "./state";
import { initials } from "./timers";
import { firstAuthForm } from "./ui";

/** Ids of the elements that are hidden */
const hidden = new Set<string>();
const element = (id: string) => ({
  textContent: "",
  classList: { toggle: (name: string, on: boolean) => void (name === "hidden" && (on ? hidden.add(id) : hidden.delete(id))) },
});

beforeEach(() => {
  const saved = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => saved.get(k) ?? null,
    setItem: (k: string, v: string) => saved.set(k, v),
    removeItem: (k: string) => saved.delete(k),
  });
  vi.stubGlobal("document", { getElementById: element });
  resetState();
});
afterEach(() => {
  vi.unstubAllGlobals();
});

it("shows the names of guests in words, and the others as they are", () => {
  expect(shownName("guest-48213")).toBe("Guest 48213");
  for (const name of ["alice", "guest-", "guest-1a", "my-guest-1"]) expect(shownName(name)).toBe(name);
  expect(initials("Guest 48213")).toBe("48");
  expect(initials("alice")).toBe("AL");
});

it("has no rating on the cards of the games", () => {
  setState({ guest: true });
  expect(gameNote("durak")).toBe("With a guest or the bot");
  setState({ lobby: { searching: { durak: 2 } } });
  expect(gameNote("durak")).not.toContain("1500");
});

describe("the menu", () => {
  const ids = ["menuGuestText", "menuUpgradeBtn", "menuLoginBtn", "watchBtn", "historyBtn", "logoutBtn", "guestBanner", "resultGuestOffer"];
  const visible = (id: string) => !hidden.has(id);

  it("offers an account to a guest between games only", () => {
    setState({ playerId: "me", guest: true });
    renderGuest();
    expect(ids.filter(visible)).toEqual(["menuGuestText", "menuUpgradeBtn", "menuLoginBtn", "guestBanner", "resultGuestOffer"]);
    setState({ gameState: { ...emptyGameState(), open: true, gameId: "g", players: [{ id: "me", username: "guest-1", hand_size: 0 }] } });
    renderGuest();
    expect(ids.filter(visible)).toEqual(["resultGuestOffer"]);
  });

  it("has everything for a registered player", () => {
    setState({ playerId: "me" });
    renderGuest();
    expect(ids.filter(visible)).toEqual(["watchBtn", "historyBtn", "logoutBtn"]);
  });
});

it("is remembered, and only an account brings the form to sign in", () => {
  setState({ playerId: "me", username: "guest-48213", guest: true });
  session.save();
  resetState();
  session.load();
  expect(state.guest).toBe(true);
  session.clear();
  expect(firstAuthForm()).toBe("start");

  setState({ playerId: "me", username: "alice", guest: false });
  session.save();
  session.clear();
  expect(firstAuthForm()).toBe("login");
});
