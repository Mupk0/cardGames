// The server sends the end of a deal together with the next deal. The finished one stays on the screen for a while:
// first the last card comes to the hand that took it, then both hands are laid on the table, and only then the next
// deal is shown. The time of the turn is running, so the player can go on earlier.

import { expectDeal } from "../../gameUi/cardMotion";
import { state } from "../../state";
import { setTwentyOne } from "./setTwentyOne";
import type { FinishedDeal } from "./state";

/** How long the last card is in the hand, its flight included */
export const LAST_CARD_MS = 1800;
/** How long the hands are on the table. The bot waits for the end of it: see newsDelay on the server. */
export const FINISHED_DEAL_MS = 5700;

let timer: ReturnType<typeof setTimeout> | undefined;
/** What the timer is for */
let timed: { deal: FinishedDeal | null; laid: boolean } = { deal: null, laid: false };

/** Shows the next deal, if the hands of the last one have been laid on the table. */
export function hideFinishedDeal(): void {
  const { finished, twentyOne } = state.gameState;
  if (finished || !twentyOne.shownDeal || !twentyOne.dealLaid) return;
  expectDeal();
  setTwentyOne({ shownDeal: null, dealLaid: false });
  timeFinishedDeal();
}

function layHands(): void {
  setTwentyOne({ dealLaid: true });
  timeFinishedDeal();
}

/** Call after a change of the game: a deal that has just ended goes through its steps in time. */
export function timeFinishedDeal(): void {
  const { shownDeal: deal, dealLaid: laid } = state.gameState.twentyOne;
  if (deal === timed.deal && laid === timed.laid) return;
  clearTimeout(timer);
  timed = { deal, laid };
  if (deal) timer = laid ? setTimeout(hideFinishedDeal, FINISHED_DEAL_MS) : setTimeout(layHands, LAST_CARD_MS);
}
