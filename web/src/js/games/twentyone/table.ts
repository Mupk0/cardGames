import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { createCardElement } from "../../cards";
import { createDeck, createDiscard } from "../../gameUi/deck";
import { hideFinishedDeal } from "./finishedDeal";

export interface TwentyOneTableSlice {
  deckSize: number;
  /** The player at the bottom, who may be watched */
  me: { name: string; won: number };
  opponent: { name: string; won: number };
  score: string;
  notes: string[];
  /** The deal that has just ended */
  finished: { number: number; won: boolean; title: string; tie: boolean; hands: { name: string; points: string; cards: CardCode[] }[] } | null;
}

function element(tag: string, className: string, text = ""): HTMLElement {
  const el = document.createElement(tag);
  el.className = className;
  el.textContent = text;
  return el;
}

function createScore({ me, opponent, score: label, notes }: TwentyOneTableSlice): HTMLElement {
  const box = element("div", "deal-score");
  const score = element("div", "deal-score__players");
  score.setAttribute("role", "img");
  score.setAttribute("aria-label", label);
  for (const { name, won } of [me, opponent]) {
    const player = element("div", "deal-score__player");
    player.append(element("div", "deal-score__number", String(won)), element("div", "deal-score__name", name));
    score.append(player);
  }
  box.append(score, ...notes.map((note) => element("div", "deal-score__note", note)));
  return box;
}

/** The number of the finished deal shown last: its panel appears smoothly only once. */
let shownNumber = 0;

function createFinishedDeal(deal: NonNullable<TwentyOneTableSlice["finished"]>): HTMLElement {
  const panel = element("div", "deal-end");
  panel.dataset.outcome = deal.won ? "won" : "lost";
  panel.classList.toggle("deal-end--new", deal.number !== shownNumber);
  panel.style.setProperty("--n", String(Math.max(...deal.hands.map((hand) => hand.cards.length))));
  panel.append(element("div", "deal-end__title", deal.title));
  const hands = element("div", "deal-end__hands");
  for (const { name, points, cards } of deal.hands) {
    const hand = element("div", "deal-end__hand");
    const row = element("div", "deal-end__cards");
    row.append(...cards.map((card) => createCardElement(card)));
    const caption = element("div", "deal-end__caption");
    caption.append(element("span", "deal-end__name", name), element("span", "deal-end__points", `: ${points}`));
    hand.append(caption, row);
    hands.append(hand);
  }
  panel.append(hands);
  if (deal.tie) panel.append(element("div", "deal-end__note", t("twentyOne.tie")));
  panel.addEventListener("click", hideFinishedDeal);
  return panel;
}

export function patchTwentyOneTable(slice: TwentyOneTableSlice): void {
  document.getElementById("tableCardsContainer")?.classList.remove("hidden");
  // The empty place of the beaten cards keeps the score in the middle
  const parts = [createDeck(null, null, slice.deckSize), createScore(slice), createDiscard(0)];
  if (slice.finished) parts.push(createFinishedDeal(slice.finished) as HTMLDivElement);
  shownNumber = slice.finished?.number ?? 0;
  document.getElementById("tableCards")?.replaceChildren(...parts);
}
