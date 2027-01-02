// The moment of Durak: a trump beats a card of another suit.

import type { CardCode } from "../../../gameTypes";
import { parseCard } from "../../cards";
import { atMoment, LANDING_MS, strike } from "../../gameUi/moments";
import type { TableCards } from "./state";

/** The trumps that lie on cards of other suits now and did not before. */
export function newTrumpBeats(before: TableCards, after: TableCards, trumpSuit: string | null): CardCode[] {
  const isTrump = (card: CardCode) => parseCard(card).suit === trumpSuit;
  return Object.entries(after).flatMap(([attack, defence]) => (defence && before[attack] !== defence && isTrump(defence) && !isTrump(attack) ? [defence] : []));
}

let shown: { gameId: string | null; pairs: TableCards } = { gameId: null, pairs: {} };

/** Call after the table has been shown. `pairs` also has the cards that the player has only chosen. */
export function markTrumpBeats(gameId: string | null, pairs: TableCards, trumpSuit: string | null): void {
  const before = shown;
  shown = { gameId, pairs };
  // After a reload the cards lie there already. A finished game has no id, but its last card counts
  if (gameId !== null && before.gameId !== gameId) return;
  for (const card of newTrumpBeats(before.pairs, pairs, trumpSuit)) {
    atMoment(LANDING_MS, () => strike(document.querySelector(`#tableCards .defend-card-overlay[data-card="${card}"]`)));
  }
}
