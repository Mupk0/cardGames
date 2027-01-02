// The moment of Twenty-one: exactly 21 points, or two aces.

import type { CardCode } from "../../../gameTypes";
import { atMoment, glow } from "../../gameUi/moments";
import { isTwoAces } from "./points";

/** The number appears with the card, which still has to come from the deck */
const SEEN_MS = 550;

export const isBestHand = (hand: CardCode[], points: number) => points === 21 || isTwoAces(hand);

let marked: { deal: string; players: Set<string> } = { deal: "", players: new Set() };

/** Marks the best hands that lie open, each of them once in a deal. `selector` finds the number of points. */
export function markBestHands(deal: string, hands: readonly { playerId: string; cards: CardCode[]; points: number; selector: string }[]): void {
  if (marked.deal !== deal) marked = { deal, players: new Set() };
  for (const { playerId, cards, points, selector } of hands) {
    if (marked.players.has(playerId) || !isBestHand(cards, points)) continue;
    marked.players.add(playerId);
    atMoment(SEEN_MS, () => glow(document.querySelector(selector)));
  }
}
