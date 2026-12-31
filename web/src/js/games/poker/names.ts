import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { parseCard } from "../../cards";
import type { PokerCombination, ShownPokerHand } from "./state";

const rankOf = (card: CardCode | undefined) => parseCard(card ?? "").value;

/** E.g. "king" or "10". */
const rankName = (rank: string) => (/\d/.test(rank) ? rank : t(`card.rank.${rank}`));

/** How many of the five cards make the combination; the others are kickers. For the rest all of them do. */
const MAIN_CARDS: Record<string, number> = { high_card: 1, pair: 2, two_pairs: 4, three_of_a_kind: 3, four_of_a_kind: 4, flush: 1 };

/** E.g. "Pair of kings". */
export function combinationName({ category, cards }: PokerCombination): string {
  const [first, , third, fourth] = cards.map(rankOf);
  const of = (rank: string) => t(`poker.ranks.of.${rank}`);
  const many = (rank: string) => t(`poker.ranks.many.${rank}`);
  switch (category) {
    case "high_card":
    case "flush":
      return t(`poker.${category}`, { rank: rankName(first) });
    case "pair":
    case "three_of_a_kind":
    case "four_of_a_kind":
      return t(`poker.${category}`, { ranks: of(first) });
    case "two_pairs":
      return t("poker.two_pairs", { high: many(first), low: many(third) });
    case "full_house":
      return t("poker.full_house", { high: many(first), low: many(fourth) });
    case "straight":
    case "straight_flush":
      return category === "straight_flush" && first === "A" ? t("poker.royal_flush") : t(`poker.${category}`, { rank: t(`poker.ranks.to.${first}`) });
    default:
      return "";
  }
}

/** With the same combinations a kicker decides. Returns its place among the cards, or -1 if it is something else. */
export function kickerPlace(hands: readonly ShownPokerHand[]): number {
  const [a, b] = hands.map(({ combination }) => combination);
  if (!a || !b || a.category !== b.category) return -1;
  const place = a.cards.findIndex((card, i) => rankOf(card) !== rankOf(b.cards[i]));
  return place >= (MAIN_CARDS[a.category] ?? a.cards.length) ? place : -1;
}

/** With the kicker, if it has decided: "Pair of kings, kicker ace". */
export function shownName({ combination }: ShownPokerHand, kicker: number): string {
  if (kicker < 0) return combinationName(combination);
  // Both have the same pairs, and their names would make a very long text
  const name = combination.category === "two_pairs" ? t("poker.twoPairs") : combinationName(combination);
  return t("poker.withKicker", { name, rank: rankName(rankOf(combination.cards[kicker])) });
}
