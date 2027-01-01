import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { makeCardDraggable } from "../../dragDrop";
import { makeCardButton } from "../../gameUi/cardKeyboard";
import { createDeck } from "../../gameUi/deck";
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
  const choice = element("div", "uno-choice");
  const title = element("div", "uno-choice__title", t("uno.chooseColor"));
  title.setAttribute("aria-hidden", "true"); // the name of the group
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
  choice.append(title, group);
  return choice;
}

function createColorLabel(color: string): HTMLElement {
  const label = element("div", "uno-color");
  if (!color) return label;
  const title = element("span", "uno-color__label", t("uno.labelColor"));
  title.append(element("span", "visually-hidden", ": "));
  label.append(title, element("span", "uno-color__name", colorName(color)));
  return label;
}

export function patchUnoTable(slice: UnoTableSlice): void {
  document.getElementById("tableCardsContainer")?.classList.remove("hidden");
  const deck = createDeck(null, null, slice.deckSize + 1); // no card of it lies open
  deck.querySelector(".deck-size")!.textContent = String(slice.deckSize);
  deck.classList.toggle("deck--draw", slice.canDraw);
  if (slice.canDraw) deck.addEventListener("click", drawCard); // the same as the button
  // The whole table has the color in play, and its sign for those who mix the colors up
  const { dataset } = document.getElementById("gameSection")!;
  dataset.color = slice.choosing ? "choice" : slice.color;
  const sign = createColorSign(slice.color, "table-sign uno-table-sign");
  const notes = element("div", "uno-notes");
  notes.append(...slice.notes.map((note) => element("div", "uno-note", note)));
  // Under the choice of a color the pile keeps its place: a card that is taken back goes from there
  const parts = slice.choosing ? [deck, createPile(slice), createColorChoice()] : [sign, createColorLabel(slice.color), deck, createPile(slice), notes];
  document.getElementById("tableCards")?.replaceChildren(...parts);
}
