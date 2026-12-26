import type { CardCode } from "../../gameTypes";
import { cardCount, t } from "../../i18n/i18n";
import { createCardElement, createFaceDownCardElement, sortCards } from "../cards";
import { setText } from "../dom";
import { makeCardDraggable } from "../dragDrop";
import { showWarning } from "../notifications";
import { keepHandFocus } from "./cardKeyboard";
import { layOutHand } from "./fan";

/** What the player can do with a card now. */
export interface CardUse {
  playable: boolean;
  /** Looks unsuitable. Without it a card that cannot be played looks as usual: it is not the player's turn */
  dimmed: boolean;
  /** Why it cannot be played, shown after a click */
  problem: string | null;
}

export interface HandView {
  /** Instead of the own hand: a player whose cards are not known */
  watched: { name: string; size: number } | null;
  hand: CardCode[];
  /** Cards of the hand that are shown somewhere else */
  away: CardCode[];
  trumpSuit: string | null;
  useOf(card: CardCode): CardUse;
  onPlay(card: CardCode): void;
}

/** Rebuilds the hand at the bottom: the player's own, or face down if the game is only watched. */
export function patchHand(view: HandView): void {
  keepHandFocus(() => rebuildHand(view));
}

function rebuildHand(view: HandView): void {
  const handEl = document.getElementById("hand");
  if (!handEl) return;

  handEl.innerHTML = "";
  const { watched } = view;
  setText("hand-heading", watched ? t("watch.hand", { name: watched.name, cards: cardCount(watched.size) }) : t("game.yourHandHeading"));
  if (watched) {
    layOutHand(handEl, Array.from({ length: watched.size }, createFaceDownCardElement));
    return;
  }

  if (view.hand.length === 0) {
    const empty = document.createElement("div");
    empty.className = "hand-empty";
    empty.textContent = t("game.handEmpty");
    handEl.appendChild(empty);
    return;
  }

  const shown = sortCards(view.hand, view.trumpSuit).filter((card) => !view.away.includes(card));
  layOutHand(handEl, shown.map((card) => createHandCard(card, view)));
}

function createHandCard(card: CardCode, view: HandView): HTMLElement {
  const { playable, dimmed, problem } = view.useOf(card);
  const el = createCardElement(card, view.trumpSuit);
  el.classList.toggle("hand-card--playable", playable);
  el.classList.toggle("hand-card--dimmed", dimmed);
  el.setAttribute("aria-disabled", String(!playable));
  if (playable) makeCardDraggable(el, card);
  el.onclick = () => {
    if (playable) view.onPlay(card);
    else if (problem) showWarning(problem);
  };
  return el;
}
