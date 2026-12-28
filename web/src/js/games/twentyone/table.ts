import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { createCardElement } from "../../cards";
import { createDeck, createDiscard } from "../../gameUi/deck";
import { hideFinishedDeal } from "./finishedDeal";

interface LaidHand {
  playerId: string;
  name: string;
  points: string;
  won: boolean;
  cards: CardCode[];
}

export interface TwentyOneTableSlice {
  deckSize: number;
  /** The player at the bottom, who may be watched */
  me: { name: string; won: number };
  opponent: { name: string; won: number };
  score: string;
  notes: string[];
  /** The deal that has just ended, with the hands on the table */
  finished: { title: string; tie: boolean; hands: LaidHand[] } | null;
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

function createLaidHand({ playerId, name, points, won, cards }: LaidHand): HTMLElement {
  const hand = element("div", "deal-end__hand");
  hand.dataset.player = playerId;
  hand.classList.toggle("deal-end__hand--won", won);
  const row = element("div", "deal-end__cards");
  row.append(...cards.map((card) => createCardElement(card)));
  const caption = element("div", "deal-end__caption");
  caption.append(element("span", "deal-end__name", name), element("span", "deal-end__points", `: ${points}`));
  hand.append(caption, row);
  return hand;
}

/** Both hands lie open on the felt, the one of the opponent on their side of the table. */
function createFinishedDeal({ title, tie, hands }: NonNullable<TwentyOneTableSlice["finished"]>): HTMLElement {
  const table = element("div", "deal-end");
  table.style.setProperty("--n", String(Math.max(...hands.map((hand) => hand.cards.length))));
  const result = element("div", "deal-end__result");
  result.append(element("div", "deal-end__title", title));
  if (tie) result.append(element("div", "deal-end__note", t("twentyOne.tie")));
  const [opponent, me] = hands.map(createLaidHand);
  table.append(opponent, result, me);
  table.addEventListener("click", hideFinishedDeal);
  return table;
}

export function patchTwentyOneTable(slice: TwentyOneTableSlice): void {
  document.getElementById("tableCardsContainer")?.classList.remove("hidden");
  // The empty place of the beaten cards keeps the score in the middle
  const parts = slice.finished
    ? [createFinishedDeal(slice.finished)]
    : [createDeck(null, null, slice.deckSize), createScore(slice), createDiscard(0)];
  document.getElementById("tableCards")?.replaceChildren(...parts);
}
