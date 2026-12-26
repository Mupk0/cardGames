import type { CardCode, TableCards } from "../../gameTypes";
import { t } from "../../i18n/i18n";
import { suitIcon } from "../cardArt";
import {
  createCardElement,
  createFaceDownCardElement,
  getSuitColor,
} from "../cards";
import { unselectCard } from "../game";
import { cardLabel, makeCardButton } from "./cardKeyboard";
import { handleDropOnAttackCard, reinitDropZone } from "../dragDrop";

/** The deck with the trump card under it; the trump suit alone when the deck is over. */
function createDeck(trumpCard: string | null, trumpSuit: string | null, deckSize: number): HTMLDivElement {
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
function createDiscard(size: number): HTMLDivElement {
  const pile = document.createElement("div");
  pile.className = "discard";
  for (let i = 0; i < Math.min(PILE_MAX, size); i++) pile.appendChild(createFaceDownCardElement());
  if (size > 0) {
    pile.title = t("game.discarded", { n: size });
    pile.setAttribute("role", "img");
    pile.setAttribute("aria-label", pile.title);
  }
  return pile;
}

/** Lets the defender drop a card anywhere on the pair. */
function acceptDrop(pair: HTMLElement, attackCard: CardCode): void {
  pair.addEventListener("dragover", (e) => {
    e.preventDefault();
    e.stopPropagation();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    pair.classList.add("drag-over-zone");
  });
  pair.addEventListener("dragleave", (e) => {
    if (!pair.contains(e.relatedTarget as Node | null)) pair.classList.remove("drag-over-zone");
  });
  pair.addEventListener("drop", (e) => {
    pair.classList.remove("drag-over-zone");
    handleDropOnAttackCard(attackCard, e);
  });
}

export interface GameTablePatchSlice {
  tableCardsToRender: TableCards;
  pendingAttacks: CardCode[];
  /** Opponent's selected cards, shown face down */
  hiddenPendingCount: number;
  trumpCard: string | null;
  trumpSuit: string | null;
  deckSize: number;
  discardSize: number;
  showBeatenCards: boolean;
  playerId: string;
  defenderId: string | null;
  currentPlayer: string | null;
  finished: boolean;
  isMyDefendTurn: boolean;
  hasPendingAttacks: boolean;
  hasCommittedCards: boolean;
}

/** Rebuild deck/trump + pending + committed table DOM from a state slice. */
export function patchGameTableFromSlice(slice: GameTablePatchSlice): void {
  const tableCardsContainer = document.getElementById("tableCardsContainer");
  const tableCardsEl = document.getElementById("tableCards");
  if (!tableCardsContainer || !tableCardsEl) return;

  tableCardsEl.innerHTML = "";
  reinitDropZone();

  tableCardsContainer.classList.remove("hidden");

  tableCardsEl.appendChild(createDeck(slice.trumpCard, slice.trumpSuit, slice.deckSize || 0));

  const board = document.createElement("div");
  board.className = "board";
  const cards = document.createElement("div");
  cards.className = "board-cards";
  board.appendChild(cards);

  if (slice.hasCommittedCards) {
    const row = document.createElement("div");
    row.className = "board-cards-row";
    Object.entries(slice.tableCardsToRender).forEach(([attackCard, defendCard]) => {
      const pair = document.createElement("div");
      pair.className = "table-card-pair";
      const attackCardEl = createCardElement(attackCard, slice.trumpSuit);
      pair.appendChild(attackCardEl);

      if (defendCard) {
        const defendCardEl = createCardElement(defendCard, slice.trumpSuit);
        defendCardEl.classList.add("defend-card-overlay");
        pair.appendChild(defendCardEl);
      } else if (slice.isMyDefendTurn && !slice.finished) {
        pair.classList.add("droppable-attack-zone");
        pair.dataset.label = t("game.beatHere");
        attackCardEl.classList.add("droppable-attack-card");
        attackCardEl.setAttribute("data-attack-card", attackCard);
        acceptDrop(pair, attackCard);
      }
      row.appendChild(pair);
    });
    cards.appendChild(row);
  }

  if (slice.hasPendingAttacks) {
    const row = document.createElement("div");
    row.className = "board-cards-row board-card-area--pending";
    slice.pendingAttacks.forEach((card) => {
      const cardEl = createCardElement(card, slice.trumpSuit);
      cardEl.classList.add("card--selected");
      makeCardButton(cardEl, t("game.takeBack", { card: cardLabel(card, slice.trumpSuit) }), () => unselectCard(card));
      row.appendChild(cardEl);
    });
    for (let i = 0; i < slice.hiddenPendingCount; i++) {
      row.appendChild(createFaceDownCardElement());
    }
    cards.appendChild(row);
  }

  // The cards become smaller if there are too many of them for the place, see game.css
  const count = cards.querySelectorAll(".table-card-pair, .board-card-area--pending > .card").length || 1;
  for (const [name, columns] of [["--n", 1], ["--half", 2], ["--third", 3]] as const) {
    cards.style.setProperty(name, String(Math.ceil(count / columns)));
  }
  tableCardsEl.appendChild(board);

  tableCardsEl.appendChild(createDiscard(slice.discardSize));
}
