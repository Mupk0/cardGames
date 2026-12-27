import type { Incoming, ServerTableState } from "../../../gameTypes";
import type { DealHand, FinishedDeal, TableState, TwentyOneStateMessage } from "../../../wsproto/messages.gen";

/** The fields of `twenty_one_state`. */
export type TwentyOneMessage = ServerTableState & Omit<Incoming<TwentyOneStateMessage>, keyof TableState | "type">;

export type { DealHand, FinishedDeal };

/** What only Twenty-one has. The rest of the game is in GameStateShape. */
export interface TwentyOneState {
  /** Of the player's own hand */
  points: number;
  dealerId: string | null;
  /** The number of the deal, from 1 */
  deal: number;
  /** Player id -> how many deals they have won */
  won: Record<string, number>;
  dealsToWin: number;
  /** The deal that has just ended, while it is on the screen. The next one has begun already */
  shownDeal: FinishedDeal | null;
  /** A move is on its way to the server. The next one has to wait: it is not known yet what the card is */
  moveSent: boolean;
}

export function emptyTwentyOneState(): TwentyOneState {
  return { points: 0, dealerId: null, deal: 0, won: {}, dealsToWin: 0, shownDeal: null, moveSent: false };
}
