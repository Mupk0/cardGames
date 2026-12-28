// The server sends the end of a deal together with the next deal. The finished one stays on the screen for a while,
// so that both hands can be seen. The time of the turn is running, so any move, or a tap, takes it away.

import { state } from "../../state";
import { setTwentyOne } from "./setTwentyOne";
import type { FinishedDeal } from "./state";

export const FINISHED_DEAL_MS = 4500;

let timer: ReturnType<typeof setTimeout> | undefined;
/** The deal that the timer is for */
let timed: FinishedDeal | null = null;

export function hideFinishedDeal(): void {
  if (state.gameState.twentyOne.shownDeal) setTwentyOne({ shownDeal: null });
  timeFinishedDeal();
}

/** Call after a change of the game: a deal that has just ended will be hidden in time. */
export function timeFinishedDeal(): void {
  const { shownDeal } = state.gameState.twentyOne;
  if (shownDeal === timed) return;
  clearTimeout(timer);
  timed = shownDeal;
  if (shownDeal) timer = setTimeout(hideFinishedDeal, FINISHED_DEAL_MS);
}
