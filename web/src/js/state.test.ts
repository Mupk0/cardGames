import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { batch, currentScreen, resetState, setGame, setState, state, subscribe } from "./state";

describe("changes of the state", () => {
  let stop: () => void;
  const listener = vi.fn();

  beforeEach(() => {
    resetState();
    listener.mockReset();
    stop = subscribe(listener);
  });
  afterEach(() => stop());

  it("are announced once, when all of them are done", () => {
    listener.mockImplementation(() => {
      expect(state).toMatchObject({ playerId: "me", isSearchingForGame: true, gameState: { gameId: "g1" } });
    });
    batch(() => {
      setState({ playerId: "me" });
      batch(() => setGame({ gameId: "g1" }));
      setState({ isSearchingForGame: true });
    });
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it("are not announced if there are none", () => {
    batch(() => {});
    expect(listener).not.toHaveBeenCalled();
  });

  it("are announced even if the rest of them has failed", () => {
    expect(() =>
      batch(() => {
        setState({ playerId: "me" });
        throw new Error("test");
      })
    ).toThrow("test");
    expect(listener).toHaveBeenCalledTimes(1);
    setState({ playerId: "" });
    expect(listener).toHaveBeenCalledTimes(2);
  });
});

describe("currentScreen", () => {
  beforeEach(resetState);

  it("follows a player from the sign-in to the result", () => {
    expect(currentScreen(state)).toBe("auth");
    setState({ playerId: "me" });
    expect(currentScreen(state)).toBe("lobby");
    setState({ entering: true });
    expect(currentScreen(state)).toBe("loading");
    setState({ entering: false, isSearchingForGame: true });
    expect(currentScreen(state)).toBe("searching");
    setState({ startingGame: true });
    expect(currentScreen(state)).toBe("loading");
    setState({ startingGame: false, isSearchingForGame: false, invite: { code: "ABC", host: true, kind: "durak" } });
    expect(currentScreen(state)).toBe("inviting");
    setGame({ gameId: "g1" });
    expect(currentScreen(state)).toBe("rejoin");
    setGame({ open: true });
    expect(currentScreen(state)).toBe("loading");
    setGame({ players: [{ id: "me", username: "me" }] });
    expect(currentScreen(state)).toBe("game");
    setState({ entering: true }); // the state of the game comes before the answer that ends the loading
    expect(currentScreen(state)).toBe("game");
    setGame({ finished: true, gameId: null });
    expect(currentScreen(state)).toBe("result");
    setState({ otherTab: true });
    expect(currentScreen(state)).toBe("otherTab");
  });
});
