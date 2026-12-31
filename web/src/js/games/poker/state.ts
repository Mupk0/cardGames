import type { CardCode, Incoming, ServerTableState } from "../../../gameTypes";
import type { FinishedPokerHand, PokerCombination, PokerStateMessage, ShownPokerHand, TableState } from "../../../wsproto/messages.gen";

/** The fields of `poker_state`. */
export type PokerMessage = ServerTableState & Omit<Incoming<PokerStateMessage>, keyof TableState | "type">;

export type { FinishedPokerHand, PokerCombination, ShownPokerHand };

/** What only Poker has. The rest of the game is in GameStateShape. */
export interface PokerState {
  /** The number of the hand, from 1 */
  number: number;
  dealerId: string | null;
  /** The open cards */
  board: CardCode[];
  smallBlind: number;
  bigBlind: number;
  /** The first hand with higher blinds; 0 if they do not rise any more */
  nextLevel: number;
  nextSmallBlind: number;
  nextBigBlind: number;
  /** Player id -> chips, without the bet */
  stacks: Record<string, number>;
  /** Player id -> the bet of this round */
  bets: Record<string, number>;
  /** From the earlier rounds of betting */
  pot: number;
  /** For the player who is to move; the limits are 0 if they cannot raise */
  toCall: number;
  raiseMin: number;
  raiseMax: number;
  /** Who has just checked, while the other one thinks about it */
  checkedBy: string | null;
  /** The last hand, if it has ended by a fold and nobody has moved since */
  folded: FinishedPokerHand | null;
  /** The hands with a showdown that are still to be shown, the first one now. The game itself has gone on */
  showdowns: FinishedPokerHand[];
  /** How many cards of the board of the first one are open, and whether its result is shown */
  opened: number;
  settled: boolean;
  /** The bet that the player is choosing; null while they are not */
  raising: number | null;
  /** A move is on its way to the server, and the next one has to wait */
  moveSent: boolean;
}

export function emptyPokerState(): PokerState {
  return {
    number: 0, dealerId: null, board: [], smallBlind: 0, bigBlind: 0, nextLevel: 0, nextSmallBlind: 0,
    nextBigBlind: 0, stacks: {}, bets: {}, pot: 0, toCall: 0, raiseMin: 0, raiseMax: 0, checkedBy: null, folded: null,
    showdowns: [], opened: 0, settled: false, raising: null, moveSent: false,
  };
}
