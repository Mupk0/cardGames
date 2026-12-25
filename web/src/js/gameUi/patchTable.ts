import type { CardCode, TableCards } from "../../gameTypes";
import { t } from "../../i18n/i18n";
import {
  createCardElement,
  createFaceDownCardElement,
  getSuitColor,
  getSuitSymbol,
} from "../cards";
import { unselectCardFromUi } from "../handPlayAction";
import { cardLabel, makeCardButton } from "./cardKeyboard";
import { handleDropOnAttackCard, reinitDropZone } from "../dragDrop";

type AttackCardEl = HTMLElement & {
  _dropHandlersAdded?: boolean;
  _dragoverHandler?: (e: DragEvent) => void;
  _dragleaveHandler?: (e: DragEvent) => void;
  _dropHandler?: (e: DragEvent) => void;
};

function styleCardElement(cardEl: HTMLElement, useTableSize = false) {
  if (useTableSize) {
    cardEl.classList.add("card-styled-table");
  } else {
    cardEl.classList.add("card-styled");
  }
}

function createTrumpLabel(): HTMLDivElement {
  return document.createElement("div");
}

function createTrumpContainer(
  trumpCard: string | null,
  trumpSuit: string | null,
  deckSize: number
): HTMLDivElement {
  const trumpContainer = document.createElement("div");
  trumpContainer.className = "trump-container";

  const trumpLabel = createTrumpLabel();
  trumpContainer.appendChild(trumpLabel);

  if (trumpCard) {
    const trumpCardEl = createCardElement(trumpCard, trumpSuit);
    trumpCardEl.classList.add("trump-card-display");

    const trumpCardDealt = deckSize === 0;
    if (trumpCardDealt) {
      trumpCardEl.classList.add("trump-card-dealt");
      trumpCardEl.title = t("game.trumpDealtTitle");
    }

    trumpContainer.appendChild(trumpCardEl);
  } else if (trumpSuit) {
    const trumpCardEl = document.createElement("div");
    trumpCardEl.className = "card trump trump-card-placeholder";

    const trumpValue = document.createElement("div");
    trumpValue.className = "card-value trump-value";
    trumpValue.textContent = "★";

    const trumpSuitEl = document.createElement("div");
    trumpSuitEl.className = "card-suit trump-suit-large";
    trumpSuitEl.textContent = getSuitSymbol(trumpSuit);
    const suitColor = getSuitColor(trumpSuit);
    trumpSuitEl.classList.add(suitColor === "red" ? "red" : "black");

    trumpCardEl.appendChild(trumpValue);
    trumpCardEl.appendChild(trumpSuitEl);
    trumpContainer.appendChild(trumpCardEl);
  }

  return trumpContainer;
}

export interface GameTablePatchSlice {
  tableCardsToRender: TableCards;
  pendingAttacks: CardCode[];
  /** Opponent's selected cards, shown face down */
  hiddenPendingCount: number;
  trumpCard: string | null;
  trumpSuit: string | null;
  deckSize: number;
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

  const deckTrumpSection = document.createElement("div");
  deckTrumpSection.className = "deck-trump-section deck-trump-section--board";

  const deckContainer = document.createElement("div");
  deckContainer.className = "deck-container deck-container--on-board";

  const deckCardStack = document.createElement("div");
  deckCardStack.className = "deck-card-stack";

  const deckSize = slice.deckSize || 0;
  if (deckSize > 0) {
    const cardsToShow = Math.min(3, deckSize);
    for (let i = 0; i < cardsToShow; i++) {
      const faceDownCard = createFaceDownCardElement();
      faceDownCard.classList.add("deck-stack-face", `deck-stack-face--layer${i}`);
      deckCardStack.appendChild(faceDownCard);
    }

    const deckSizeLabel = document.createElement("div");
    deckSizeLabel.textContent = `${deckSize}`;
    deckSizeLabel.className = "deck-size-label";
    deckCardStack.appendChild(deckSizeLabel);
  } else {
    const emptyDeck = document.createElement("div");
    emptyDeck.className = "empty-deck";
    emptyDeck.textContent = t("game.deckEmpty");
    deckCardStack.appendChild(emptyDeck);
  }

  deckContainer.appendChild(deckCardStack);
  deckTrumpSection.appendChild(deckContainer);

  if (slice.trumpCard || slice.trumpSuit) {
    const trumpContainer = createTrumpContainer(
      slice.trumpCard,
      slice.trumpSuit,
      slice.deckSize
    );
    trumpContainer.classList.add("trump-container--under-deck");
    deckTrumpSection.appendChild(trumpContainer);
  }

  tableCardsEl.appendChild(deckTrumpSection);

  const shouldShowGameCards =
    slice.hasPendingAttacks || slice.hasCommittedCards || slice.isMyDefendTurn;

  if (!shouldShowGameCards) {
    return;
  }

  if (slice.isMyDefendTurn && slice.hasCommittedCards) {
    console.debug(`🛡️ Defender turn: Showing ${Object.keys(slice.tableCardsToRender).length} attack card(s) on board`);
  }

  if (slice.hasPendingAttacks) {
    console.debug(`📋 Displaying ${slice.pendingAttacks.length} pending attack card(s) on board`);
    const pendingSection = document.createElement("div");
    pendingSection.className = "board-card-area board-card-area--pending";

    const pendingCardsContainer = document.createElement("div");
    pendingCardsContainer.className = "board-cards-row board-cards-row--pending";

    slice.pendingAttacks.forEach((card) => {
      const cardEl = createCardElement(card, slice.trumpSuit);
      styleCardElement(cardEl, true);
      cardEl.classList.add("card--selected");
      makeCardButton(cardEl, t("game.takeBack", { card: cardLabel(card, slice.trumpSuit) }), () => unselectCardFromUi(card));
      pendingCardsContainer.appendChild(cardEl);
    });
    for (let i = 0; i < slice.hiddenPendingCount; i++) {
      const cardEl = createFaceDownCardElement();
      styleCardElement(cardEl, true);
      pendingCardsContainer.appendChild(cardEl);
    }

    pendingSection.appendChild(pendingCardsContainer);
    tableCardsEl.appendChild(pendingSection);
  }

  if (slice.hasCommittedCards) {
    const committedSection = document.createElement("div");
    committedSection.className = `board-card-area board-card-area--committed${slice.hasPendingAttacks ? " board-card-area--after-pending" : ""}`;

    const committedCardsContainer = document.createElement("div");
    committedCardsContainer.className = "board-cards-row board-cards-row--committed";

    if (slice.showBeatenCards) {
      console.debug(`🎴 Rendering ${Object.keys(slice.tableCardsToRender).length} beaten card pairs from snapshot`);
    }

    Object.entries(slice.tableCardsToRender).forEach(([attackCard, defendCard]) => {
      const pairWrapper = document.createElement("div");
      pairWrapper.className = "table-card-pair";

      const attackCardEl = createCardElement(attackCard, slice.trumpSuit);
      styleCardElement(attackCardEl, true);
      pairWrapper.appendChild(attackCardEl);

      if (defendCard) {
        const defendCardEl = createCardElement(defendCard, slice.trumpSuit);
        styleCardElement(defendCardEl, true);
        defendCardEl.classList.add("defend-card-overlay");
        pairWrapper.appendChild(defendCardEl);
      }

      if (!defendCard) {
        const isDefender = slice.defenderId === slice.playerId;
        const isCurrentPlayer = slice.currentPlayer === slice.playerId;
        const isMyDefendTurn = isDefender && isCurrentPlayer;

        if (isMyDefendTurn && !slice.finished) {
          pairWrapper.classList.add("droppable-attack-zone");
          attackCardEl.classList.add("droppable-attack-card");
          attackCardEl.setAttribute("data-attack-card", attackCard);
          attackCardEl.draggable = false;

          const el = attackCardEl as AttackCardEl;
          if (!el._dropHandlersAdded) {
            const dragoverHandler = (e: DragEvent) => {
              e.preventDefault();
              e.stopPropagation();
              if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
              attackCardEl.classList.add("drag-over-attack");
              pairWrapper.classList.add("drag-over-zone");
            };

            const dragleaveHandler = (e: DragEvent) => {
              if (!attackCardEl.contains(e.relatedTarget as Node | null)) {
                attackCardEl.classList.remove("drag-over-attack");
                pairWrapper.classList.remove("drag-over-zone");
              }
            };

            const dropHandler = (e: DragEvent) => {
              e.preventDefault();
              e.stopPropagation();
              attackCardEl.classList.remove("drag-over-attack");
              pairWrapper.classList.remove("drag-over-zone");
              handleDropOnAttackCard(attackCard, e);
            };

            attackCardEl.addEventListener("dragover", dragoverHandler);
            attackCardEl.addEventListener("dragleave", dragleaveHandler);
            attackCardEl.addEventListener("drop", dropHandler);

            el._dropHandlersAdded = true;
            el._dragoverHandler = dragoverHandler;
            el._dragleaveHandler = dragleaveHandler;
            el._dropHandler = dropHandler;
          }
        }
      }

      committedCardsContainer.appendChild(pairWrapper);
    });

    committedSection.appendChild(committedCardsContainer);
    tableCardsEl.appendChild(committedSection);
  }

  if (slice.hasPendingAttacks) {
    console.debug(
      `✅ Board visible with ${slice.pendingAttacks.length} pending attack(s): ${slice.pendingAttacks.join(", ")}`
    );
  }
}
