import { describe, expect, it, vi } from "vitest";
import { emptyGameState, type GameStateShape } from "../state";
import { connectionNews, turnNews } from "./moveNews";

vi.mock("../accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));

const game = (change: Partial<GameStateShape>): GameStateShape => ({ ...emptyGameState(), open: true, gameId: "g1", ...change });

describe("turnNews", () => {
  it("tells once whose turn it is and how the game has ended", () => {
    const mine = game({ currentPlayer: "me" });
    const theirs = game({ currentPlayer: "other" });
    const lost = { ...mine, finished: true, winner: "me" };
    expect(turnNews(theirs, mine, "me")).toEqual(["Your turn"]);
    expect(turnNews(mine, theirs, "me")).toEqual(["Your opponent's turn"]);
    expect(turnNews(mine, mine, "me")).toEqual([]);
    expect(turnNews(mine, lost, "me")).toEqual(["You Lost"]);
    expect(turnNews(lost, lost, "me")).toEqual([]);
  });

  it("names the winner to those who watch", () => {
    const watched = { watching: true, players: [{ id: "a", username: "Ann" }, { id: "b", username: "Bob" }] };
    expect(turnNews(game(watched), game({ ...watched, finished: true, winner: "a" }), "me")).toEqual(["Bob wins!"]);
  });
});

describe("connectionNews", () => {
  it("tells once that the opponent has lost the connection or is back", () => {
    const table = (offline?: boolean) => game({ players: [{ id: "me" }, { id: "other", username: "Ann", offline }] });
    expect(connectionNews(table(), table(true), "me")).toEqual(["Ann has lost the connection"]);
    expect(connectionNews(table(true), table(true), "me")).toEqual([]);
    expect(connectionNews(table(true), table(), "me")).toEqual(["Ann is back"]);
    expect(connectionNews(table(true), { ...table(), finished: true }, "me")).toEqual([]);
    expect(connectionNews(game({}), table(true), "me")).toEqual([]);
  });
});
