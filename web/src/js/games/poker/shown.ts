// The game as it is on the screen: while a showdown is shown, the next hand is not, although the server has begun it.

import type { CardCode } from "../../../gameTypes";
import type { GameStateShape } from "../../state";
import type { FinishedPokerHand, PokerState } from "./state";

export interface ShownGame {
  number: number;
  dealerId: string | null;
  board: CardCode[];
  pot: number;
  stacks: Record<string, number>;
  bets: Record<string, number>;
  /** The hands that lie open, by the player; null if there is no showdown */
  hands: Record<string, CardCode[]> | null;
  /** The showdown whose result is known already */
  result: FinishedPokerHand | null;
}

/** How a hand has changed the chips of a player: both have put a half of the pot in it. */
function gain({ pot, winner_id: winner }: FinishedPokerHand, id: string): number {
  if (!winner) return 0;
  return winner === id ? pot / 2 : -pot / 2;
}

/** The chips of the players during a showdown. Only those of the present hand are known, so the way back is counted.
    Both players have put the same in every pot. */
function stacksAt({ showdowns, stacks, bets, pot, settled, folded }: PokerState): Record<string, number> {
  const [hand, ...later] = showdowns;
  return Object.fromEntries(
    Object.entries(stacks).map(([id, stack]) => {
      const after = [...later, ...(folded ? [folded] : [])].reduce((chips, next) => chips - gain(next, id), stack + (bets[id] ?? 0) + pot / 2);
      return [id, settled ? after : after - gain(hand, id) - hand.pot / 2];
    })
  );
}

export function shownGame({ poker }: Pick<GameStateShape, "poker">): ShownGame {
  const { number, dealerId, board, pot, stacks, bets, showdowns, opened, settled } = poker;
  const [hand] = showdowns;
  if (!hand) return { number, dealerId, board, pot, stacks, bets, hands: null, result: null };
  return {
    number: hand.number,
    dealerId: hand.dealer_id,
    board: hand.board.slice(0, opened),
    pot: hand.pot,
    stacks: stacksAt(poker),
    bets: {},
    hands: Object.fromEntries(hand.hands.map(({ player_id: id, cards }) => [id, cards])),
    result: settled ? hand : null,
  };
}
