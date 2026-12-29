import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { closeHistory } from "./history";
import { closeLeaderboard } from "./leaderboard";
import { giveWayToOtherTab, logout } from "./logout";
import { showWarning } from "./notifications";
import { currentScreen, emptyGameState, resetState, session, setState, state } from "./state";
import { closeWatchList } from "./watch";

vi.mock("./notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showSuccess: vi.fn(), showWarning: vi.fn() }));
vi.mock("./history", () => ({ closeHistory: vi.fn() }));
vi.mock("./leaderboard", () => ({ closeLeaderboard: vi.fn() }));
vi.mock("./watch", () => ({ closeWatchList: vi.fn() }));
vi.mock("./accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));

const socket = { readyState: 1, send: vi.fn(), close: vi.fn() };

describe("the end of the work with the server", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal("WebSocket", { OPEN: 1 });
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null, querySelectorAll: () => [] });
    vi.spyOn(session, "clear").mockImplementation(() => {});
    vi.spyOn(session, "claimedByOtherTab").mockReturnValue(false);
    resetState();
    setState({
      playerId: "me", username: "Ann", authToken: "token", connected: true, socket: socket as unknown as WebSocket,
      gameState: { ...emptyGameState(), open: true, gameId: "g1", hand: ["AS"] }, isSearchingForGame: true, lobby: { searching: {} },
    });
  });
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  const expectNothingLeft = () => {
    expect(state).toMatchObject({ authToken: "", connected: false, socket: null, isSearchingForGame: false, lobby: null });
    expect(state.gameState).toEqual(emptyGameState());
    for (const close of [closeHistory, closeLeaderboard, closeWatchList, socket.close]) expect(close).toHaveBeenCalledOnce();
  };

  it("a logout leaves the lobby and removes everything about the player", () => {
    logout();
    expect(socket.send.mock.calls).toEqual([['{"type":"leave_lobby"}']]);
    expectNothingLeft();
    expect(state).toMatchObject({ playerId: "", username: "" });
    expect(currentScreen(state)).toBe("auth");
    expect(session.clear).toHaveBeenCalledOnce();
    expect(showWarning).not.toHaveBeenCalled();
  });

  it("an expired session is explained", () => {
    logout(true);
    expect(socket.send).not.toHaveBeenCalled();
    expectNothingLeft();
    expect(showWarning).toHaveBeenCalledOnce();
  });

  it("a logout does not forget the newer login of another tab", () => {
    vi.mocked(session.claimedByOtherTab).mockReturnValue(true);
    logout();
    expect(session.clear).not.toHaveBeenCalled();
  });

  it("another tab gets the game, and the player stays signed in", () => {
    giveWayToOtherTab();
    expectNothingLeft();
    expect(state).toMatchObject({ playerId: "me", username: "Ann", otherTab: true });
    expect(session.clear).not.toHaveBeenCalled();
  });
});
