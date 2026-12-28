import type { CardCode } from "../../../gameTypes";
import { pointCount, t } from "../../../i18n/i18n";
import { parseCard } from "../../cards";

const LIMIT = 21;

/** The best hand. The server counts it as 22 points, like some hands that are over the limit. */
export function isTwoAces(hand: CardCode[]): boolean {
  return hand.length === 2 && hand.every((card) => parseCard(card).value === "A");
}

/** Another card could only do harm, and the server does not give it. */
export function isComplete(hand: CardCode[], points: number): boolean {
  return points >= LIMIT || isTwoAces(hand);
}

/** E.g. "17 points", "Two aces" or "23 points, too many". */
export function pointsText(hand: CardCode[], points: number): string {
  if (isTwoAces(hand)) return t("twentyOne.twoAces");
  return points > LIMIT ? t("twentyOne.bust", { points: pointCount(points) }) : pointCount(points);
}
