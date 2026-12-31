// The bets as far as the player needs them before a move. The server checks everything again.

import type { GameStateShape } from "../../state";
import type { PokerState } from "./state";

const sum = (chips: Record<string, number>) => Object.values(chips).reduce((all, n) => all + n, 0);

/** The highest bet of this round. */
export const highestBet = ({ bets }: Pick<PokerState, "bets">) => Math.max(0, ...Object.values(bets));

export const clampBet = (bet: number, { raiseMin, raiseMax }: PokerState) => Math.min(raiseMax, Math.max(raiseMin, bet));

/** A raise by a part of the pot, which is counted as it will be after the call. */
export function potBet(poker: PokerState, part: number): number {
  const pot = poker.pot + sum(poker.bets) + poker.toCall;
  return clampBet(highestBet(poker) + Math.round(part * pot), poker);
}

/** All the chips of the player, or as many as the opponent is able to call: there is nothing to bet after it. */
export const isAllIn = (bet: number, { raiseMax }: PokerState) => bet >= raiseMax;

/** The player may move, no move is on its way, and the cards of this hand are on the screen. */
export function canMove(game: GameStateShape, playerId: string): boolean {
  const { showdowns, moveSent } = game.poker;
  return !game.finished && !game.watching && game.currentPlayer === playerId && !moveSent && showdowns.length === 0;
}
