import { cardCount, t } from "../../i18n/i18n";
import { suitIcon } from "../cardArt";
import { createCardElement, createFaceDownCardElement, createSuitElement, getSuitColor } from "../cards";

/** The trump as the background of the table, and its name. Screen readers have it next to the deck. */
export function createTrump(trumpSuit: string): HTMLElement[] {
  const sign = createSuitElement("div", `table-sign table-sign--${getSuitColor(trumpSuit)}`, trumpSuit);
  const title = document.createElement("div");
  title.className = "table-trump";
  const label = document.createElement("div");
  label.textContent = t("game.trumpTitle");
  const name = document.createElement("div");
  name.className = "table-trump__name";
  name.textContent = t(`card.suitName.${trumpSuit}`);
  title.append(label, name);
  for (const el of [sign, title]) el.setAttribute("aria-hidden", "true");
  return [sign, title];
}

/** The deck with the trump card under it; the trump suit alone when the deck is over. */
export function createDeck(trumpCard: string | null, trumpSuit: string | null, deckSize: number): HTMLDivElement {
  const deck = document.createElement("div");
  deck.className = "deck";

  if (deckSize === 0) {
    if (trumpSuit) {
      const suit = document.createElement("div");
      suit.className = `deck-suit deck-suit--${getSuitColor(trumpSuit)}`;
      suit.dataset.suit = trumpSuit;
      suit.innerHTML = suitIcon(trumpSuit);
      suit.title = t("game.trumpDealtTitle");
      suit.setAttribute("role", "img");
      suit.setAttribute("aria-label", `${t("game.labelTrumpSuit")}: ${t(`card.suit.${trumpSuit}`)}`);
      deck.appendChild(suit);
    }
    return deck;
  }

  if (trumpCard) {
    const card = createCardElement(trumpCard, trumpSuit);
    card.classList.add("deck-trump");
    deck.appendChild(card);
  }
  // The trump card is the last one of the deck
  for (let i = 0; i < Math.min(3, deckSize - 1); i++) {
    const card = createFaceDownCardElement();
    card.classList.add(`deck-face--${i}`);
    deck.appendChild(card);
  }
  const size = document.createElement("div");
  size.className = "deck-size";
  size.textContent = String(deckSize);
  deck.appendChild(size);
  return deck;
}

const PILE_MAX = 6;

/** The beaten cards, thrown together face down. */
export function createDiscard(size: number): HTMLDivElement {
  const pile = document.createElement("div");
  pile.className = "discard";
  for (let i = 0; i < Math.min(PILE_MAX, size); i++) pile.appendChild(createFaceDownCardElement());
  if (size > 0) {
    pile.title = t("game.discarded", { cards: cardCount(size) });
    pile.setAttribute("role", "img");
    pile.setAttribute("aria-label", pile.title);
  }
  return pile;
}
