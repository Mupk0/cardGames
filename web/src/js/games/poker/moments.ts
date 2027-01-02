// The moments of Poker: the chips go to the bets, to the pot and to the winner, and a player is all in.

import { atMoment, dimTable, flyChips, type Spot, spotOf } from "../../gameUi/moments";
import type { ShownGame } from "./shown";

export interface PokerMoment extends Pick<ShownGame, "number" | "pot" | "stacks" | "bets"> {
  gameId: string;
  /** Once it is known, in the hand with this number; empty if the pot is divided */
  winner: { number: number; id: string } | null;
}

export type ChipPlace = { player: string } | { bet: string } | "pot";
export interface ChipMove { from: ChipPlace; to: ChipPlace; chips: number }

const sum = (chips: Record<string, number>) => Object.values(chips).reduce((all, n) => all + n, 0);
const ids = ({ stacks }: PokerMoment) => Object.keys(stacks);

/** Where the chips have gone between two states of the screen. */
export function chipMoves(before: PokerMoment, after: PokerMoment): ChipMove[] {
  if (before.gameId !== after.gameId || before.number === 0) return [];
  const moves: ChipMove[] = [];
  if (before.number === after.number) {
    for (const id of ids(after)) {
      const [bet, last] = [after.bets[id] ?? 0, before.bets[id] ?? 0];
      if (bet > last) moves.push({ from: { player: id }, to: { bet: id }, chips: bet - last });
      if (bet < last && after.pot > before.pot) moves.push({ from: { bet: id }, to: "pot", chips: last });
    }
    // A call ends the round: these chips have never been seen as a bet
    if (after.pot > before.pot) {
      for (const id of ids(after)) {
        const called = (before.stacks[id] ?? 0) - (after.stacks[id] ?? 0);
        if (called > 0 && !after.bets[id]) moves.push({ from: { player: id }, to: "pot", chips: called });
      }
    }
  }
  if (after.winner && after.winner.number === before.number && before.winner?.number !== after.winner.number) {
    const { id: winner } = after.winner;
    for (const id of winner ? [winner] : ids(after)) moves.push({ from: "pot", to: { player: id }, chips: before.pot + sum(before.bets) });
  }
  return moves;
}

/** Somebody has just put in all the chips that they had. */
export function isNewAllIn(before: PokerMoment, after: PokerMoment): boolean {
  if (before.gameId !== after.gameId || before.number !== after.number || after.winner?.number === after.number) return false;
  return ids(after).some((id) => after.stacks[id] === 0 && (before.stacks[id] ?? 0) > 0);
}

let shown: PokerMoment = { gameId: "", number: 0, pot: 0, stacks: {}, bets: {}, winner: null };

function findSpot(place: ChipPlace, bottomId: string): Spot | null {
  if (place === "pot") return spotOf(document.querySelector(".poker-title")) ?? spotOf(document.querySelector(".poker-board"));
  if ("bet" in place) return spotOf(document.querySelector(`.poker-bet--${place.bet === bottomId ? "mine" : "theirs"}`));
  return spotOf([...document.querySelectorAll<HTMLElement>(".player-avatar")].find((el) => el.dataset.player === place.player));
}

/** From 3 to 7: more chips for a larger part of all that are in the game. */
function chipCount(chips: number, { stacks, bets, pot }: PokerMoment): number {
  const all = sum(stacks) + sum(bets) + pot;
  return 3 + Math.round((4 * Math.min(chips, all)) / Math.max(1, all));
}

/** Call around the rebuilding of the table: the old bets are gone after it. */
export function withChipMoves(after: PokerMoment, bottomId: string, rebuild: () => void): void {
  const before = shown;
  shown = after;
  const moves = chipMoves(before, after).map((move) => ({ ...move, start: findSpot(move.from, bottomId) }));
  rebuild();
  atMoment(0, () => {
    for (const { start, to, chips } of moves) {
      const end = findSpot(to, bottomId);
      if (start && end) flyChips(start, end, chipCount(chips, after));
    }
    if (isNewAllIn(before, after)) dimTable();
  });
}
