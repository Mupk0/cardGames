import type { CardCode } from "../../../gameTypes";
import type { TableCards } from "./state";
import { t } from "../../../i18n/i18n";
import { createCardElement, createFaceDownCardElement } from "../../cards";
import { makeCardDraggable } from "../../dragDrop";
import { cardLabel, makeCardButton } from "../../gameUi/cardKeyboard";
import { createCardSize } from "../../gameUi/cardSize";
import { createDeck, createDiscard, createTrump } from "../../gameUi/deck";
import { unselectCard } from "./moves";

export interface GameTablePatchSlice {
  tableCardsToRender: TableCards;
  pendingAttacks: CardCode[];
  /** Attacking card -> the player's card that will beat it at the end of the turn */
  pendingDefence: Record<CardCode, CardCode>;
  /** Opponent's selected cards, shown face down */
  hiddenPendingCount: number;
  trumpCard: string | null;
  trumpSuit: string | null;
  deckSize: number;
  discardSize: number;
  defenderId: string | null;
  currentPlayer: string | null;
  finished: boolean;
  isMyDefendTurn: boolean;
  hasPendingAttacks: boolean;
  hasCommittedCards: boolean;
}

/** A card of the player that has not been played yet: a click or dragging it off the table takes it back. */
function createSelectedCard(card: CardCode, trumpSuit: string | null): HTMLElement {
  const el = createCardElement(card, trumpSuit);
  el.classList.add("card--selected");
  makeCardButton(el, t("game.takeBack", { card: cardLabel(card, trumpSuit) }), () => unselectCard(card));
  makeCardDraggable(el, card, "table");
  return el;
}

/** Rebuild deck/trump + pending + committed table DOM from a state slice. */
export function patchGameTableFromSlice(slice: GameTablePatchSlice): void {
  const tableCardsContainer = document.getElementById("tableCardsContainer");
  const tableCardsEl = document.getElementById("tableCards");
  if (!tableCardsContainer || !tableCardsEl) return;

  tableCardsEl.innerHTML = "";

  tableCardsContainer.classList.remove("hidden");

  if (slice.trumpSuit) tableCardsEl.append(...createTrump(slice.trumpSuit));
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
        const chosen = slice.pendingDefence[attackCard];
        attackCardEl.classList.add("droppable-attack-card");
        attackCardEl.setAttribute("data-attack-card", attackCard);
        pair.dataset.dropTarget = attackCard;
        if (chosen) {
          const chosenEl = createSelectedCard(chosen, slice.trumpSuit);
          chosenEl.classList.add("defend-card-overlay");
          pair.appendChild(chosenEl);
        } else {
          const place = document.createElement("div");
          place.className = "defend-place";
          place.setAttribute("aria-hidden", "true");
          place.textContent = t("game.defendPlace");
          pair.appendChild(place);
        }
      }
      row.appendChild(pair);
    });
    cards.appendChild(row);
  }

  if (slice.hasPendingAttacks) {
    const row = document.createElement("div");
    row.className = "board-cards-row board-card-area--pending";
    slice.pendingAttacks.forEach((card) => {
      row.appendChild(createSelectedCard(card, slice.trumpSuit));
    });
    for (let i = 0; i < slice.hiddenPendingCount; i++) {
      row.appendChild(createFaceDownCardElement());
    }
    cards.appendChild(row);
  }

  // How the cards are laid out. Their size does not depend on how many there are, see game.css
  const count = cards.querySelectorAll(".table-card-pair, .board-card-area--pending > .card").length || 1;
  cards.style.setProperty("--n", String(count));
  cards.style.setProperty("--half", String(Math.max(2, Math.ceil(count / 2))));
  cards.appendChild(createCardSize());
  tableCardsEl.appendChild(board);

  tableCardsEl.appendChild(createDiscard(slice.discardSize));
}
