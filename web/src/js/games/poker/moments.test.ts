import { expect, it } from "vitest";
import { chipMoves, isNewAllIn, type PokerMoment } from "./moments";

const hand = (change: Partial<PokerMoment> = {}): PokerMoment => ({
  gameId: "g", number: 3, pot: 40, stacks: { me: 1000, he: 1000 }, bets: {}, winner: null, ...change,
});

it("moves a bet from the player, and all of them to the pot when the round ends", () => {
  const bet = hand({ stacks: { me: 900, he: 1000 }, bets: { me: 100 } });
  expect(chipMoves(hand(), bet)).toEqual([{ from: { player: "me" }, to: { bet: "me" }, chips: 100 }]);
  const called = hand({ pot: 240, stacks: { me: 900, he: 900 } });
  expect(chipMoves(bet, called)).toEqual([
    { from: { bet: "me" }, to: "pot", chips: 100 },
    { from: { player: "he" }, to: "pot", chips: 100 },
  ]);
  expect(chipMoves(called, called)).toEqual([]);
});

it("gives the pot to the winner once: after a showdown, or with the next hand after a fold", () => {
  const won = { from: "pot", to: { player: "he" }, chips: 40 };
  const shown = hand({ winner: { number: 3, id: "he" } });
  expect(chipMoves(hand(), shown)).toEqual([won]);
  expect(chipMoves(shown, hand({ number: 4, pot: 0, bets: { me: 10, he: 20 } }))).toEqual([]);
  expect(chipMoves(hand(), hand({ number: 4, pot: 0, bets: { me: 10, he: 20 }, winner: { number: 3, id: "he" } }))).toEqual([won]);
});

it("divides the pot between equal hands", () => {
  expect(chipMoves(hand(), hand({ winner: { number: 3, id: "" } })).map(({ to }) => to)).toEqual([{ player: "me" }, { player: "he" }]);
});

it("moves nothing in a game that has just appeared", () => {
  expect(chipMoves(hand({ gameId: "", number: 0 }), hand({ bets: { me: 20 } }))).toEqual([]);
  expect(chipMoves(hand({ gameId: "old" }), hand({ bets: { me: 20 } }))).toEqual([]);
});

it("notices a player who is all in, once", () => {
  const allIn = hand({ stacks: { me: 0, he: 1000 }, bets: { me: 1000 } });
  expect(isNewAllIn(hand(), allIn)).toBe(true);
  expect(isNewAllIn(allIn, allIn)).toBe(false);
  expect(isNewAllIn(hand(), hand({ stacks: { me: 900, he: 1000 } }))).toBe(false);
  expect(isNewAllIn(hand(), hand({ stacks: { me: 0, he: 2000 }, winner: { number: 3, id: "he" } }))).toBe(false);
});
