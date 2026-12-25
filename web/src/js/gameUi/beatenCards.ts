// After a successful defence the server clears the table at once. The beaten cards stay on the screen a
// little longer, but only as a picture: `state.gameState.tableCards` always holds the real table.

import type { TableCards } from "../../gameTypes";
import { state } from "../state";

export const BEATEN_CARDS_MS = 2000;

let timer: ReturnType<typeof setTimeout> | null = null;

export function hideBeatenCards(): void {
  if (timer !== null) {
    clearTimeout(timer);
    timer = null;
  }
  state.gameState.showBeatenCards = false;
  state.gameState.beatenCardsSnapshot = null;
}

/** Shows the cards for a while; onEnd is not called if they are hidden earlier. */
export function showBeatenCards(cards: TableCards, onEnd: () => void): void {
  hideBeatenCards();
  state.gameState.beatenCardsSnapshot = cards;
  state.gameState.showBeatenCards = true;
  timer = setTimeout(() => {
    hideBeatenCards();
    onEnd();
  }, BEATEN_CARDS_MS);
}
