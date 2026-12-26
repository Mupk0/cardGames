// After a successful defence the server clears the table at once. The beaten cards stay on the screen a
// little longer, but only as a picture: `state.gameState.tableCards` always holds the real table.

import type { TableCards } from "../../gameTypes";
import { setGame, state } from "../state";

export const BEATEN_CARDS_MS = 2000;

let timer: ReturnType<typeof setTimeout> | undefined;
/** The cards that the timer is for */
let timed: TableCards | null = null;

export function hideBeatenCards(): void {
  if (state.gameState.showBeatenCards) setGame({ showBeatenCards: false, beatenCardsSnapshot: null });
  timeBeatenCards();
}

/** Call after a change of the game: beaten cards that have just appeared will be hidden in time. */
export function timeBeatenCards(): void {
  const cards = state.gameState.beatenCardsSnapshot;
  if (cards === timed) return;
  clearTimeout(timer);
  timed = cards;
  if (cards) timer = setTimeout(hideBeatenCards, BEATEN_CARDS_MS);
}
