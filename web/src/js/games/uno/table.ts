import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { makeCardDraggable } from "../../dragDrop";
import { makeCardButton } from "../../gameUi/cardKeyboard";
import { createCardSize } from "../../gameUi/cardSize";
import { createDeck, createDiscard } from "../../gameUi/deck";
import { colorName, createColorSign, createUnoCard, unoCardLabel } from "./card";
import { chooseColor, drawCard, takeBack } from "./moves";
import { COLORS } from "./rules";

export interface UnoTableSlice {
  deckSize: number;
  pile: CardCode[];
  /** In play; empty until the player has chosen it */
  color: string;
  /** The black card on the pile that waits for a color */
  choosing: CardCode | null;
  canDraw: boolean;
  /** Who has one card left */
  notes: string[];
}

function element(tag: string, className: string, text = ""): HTMLElement {
  const el = document.createElement(tag);
  el.className = className;
  el.textContent = text;
  return el;
}

function createPile({ pile, choosing }: UnoTableSlice): HTMLElement {
  const el = element("div", "uno-pile");
  for (const card of pile) {
    const cardEl = createUnoCard(card);
    // The same card always lies in the same way, however many have covered it
    cardEl.style.setProperty("--turn", `${((card.charCodeAt(0) * 7 + card.charCodeAt(1) * 5 + card.charCodeAt(card.length - 1) * 11) % 21) - 10}deg`);
    if (card === choosing) {
      cardEl.classList.add("card--selected");
      makeCardButton(cardEl, t("game.takeBack", { card: unoCardLabel(card) }), takeBack);
      makeCardDraggable(cardEl, card, "table");
    }
    el.append(cardEl);
  }
  return el;
}

function createColorChoice(): HTMLElement {
  const group = element("div", "uno-colors");
  group.setAttribute("role", "group");
  group.setAttribute("aria-label", t("uno.chooseColor"));
  for (const color of COLORS) {
    const button = element("button", `uno-colors__btn look-uno-${color}`) as HTMLButtonElement;
    button.type = "button";
    button.dataset.color = color;
    button.setAttribute("aria-label", colorName(color));
    button.append(createColorSign(color), element("span", "", colorName(color)));
    button.addEventListener("click", () => chooseColor(color));
    group.append(button);
  }
  group.addEventListener("keydown", (e) => {
    if (e.key === "Escape") takeBack();
  });
  return group;
}

function createColorLabel(color: string): HTMLElement {
  const label = element("div", "uno-color");
  if (!color) return label;
  const sign = createColorSign(color, `uno-color__sign look-uno-${color}`);
  label.append(sign, element("span", "", t("uno.color", { color: colorName(color) })));
  return label;
}

export function patchUnoTable(slice: UnoTableSlice): void {
  document.getElementById("tableCardsContainer")?.classList.remove("hidden");
  const deck = createDeck(null, null, slice.deckSize + 1); // no card of it lies open
  deck.querySelector(".deck-size")!.textContent = String(slice.deckSize);
  deck.classList.toggle("deck--draw", slice.canDraw);
  if (slice.canDraw) deck.addEventListener("click", drawCard); // the same as the button
  const board = element("div", "uno-board");
  const about = element("div", "uno-about");
  if (slice.choosing) about.append(createColorChoice());
  else about.append(createColorLabel(slice.color), ...slice.notes.map((note) => element("div", "uno-note", note)));
  board.append(createPile(slice), about, createCardSize());
  // The empty place of the beaten cards keeps the pile in the middle
  document.getElementById("tableCards")?.replaceChildren(deck, board, createDiscard(0));
}
