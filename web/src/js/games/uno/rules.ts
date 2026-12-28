// The rules as far as the player needs them before a move. The server checks everything again.

import type { CardCode } from "../../../gameTypes";
import type { GameStateShape } from "../../state";

export const COLORS = ["R", "Y", "G", "B"] as const;
const VALUES = "0123456789SRD";

/** A black card has no color: "Wa", "Fb". The last letter only tells apart equal cards. */
export function parseUnoCard(card: CardCode): { color: string; value: string } {
  return { color: card.length === 3 ? card[0] : "", value: card.slice(-2, -1) };
}

export const isBlack = (card: CardCode) => parseUnoCard(card).color === "";

/** By color and value, the black cards at the right edge. Does not change the original. */
export function sortUnoCards(cards: readonly CardCode[]): CardCode[] {
  const key = (card: CardCode) => {
    const { color, value } = parseUnoCard(card);
    const place = (COLORS as readonly string[]).indexOf(color);
    return place < 0 ? 1000 + "WF".indexOf(value) : place * 100 + VALUES.indexOf(value);
  };
  return [...cards].sort((a, b) => key(a) - key(b) || a.localeCompare(b));
}

/** The key of the text why the card cannot be played on the top one, or null if it can. */
export function cardProblem(card: CardCode, { hand, uno }: Pick<GameStateShape, "hand" | "uno">): string | null {
  if (uno.drawnCard && card !== uno.drawnCard) return "serverError.only_drawn_card";
  const { color, value } = parseUnoCard(card);
  const top = uno.pile[uno.pile.length - 1];
  if (color && color !== uno.color && value !== parseUnoCard(top ?? "").value) return "serverError.card_not_playable";
  if (value === "F" && hand.some((other) => parseUnoCard(other).color === uno.color)) return "serverError.wild_four_not_allowed";
  return null;
}

/** The player may move, and no move is on its way. */
export function canMove(game: GameStateShape, playerId: string): boolean {
  return !game.finished && !game.watching && game.currentPlayer === playerId && !game.uno.sent;
}
