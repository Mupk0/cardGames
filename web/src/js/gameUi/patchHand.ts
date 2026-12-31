import type { CardCode } from "../../gameTypes";
import { cardCount, t } from "../../i18n/i18n";
import { createFaceDownCardElement } from "../cards";
import { setText } from "../dom";
import { makeCardDraggable } from "../dragDrop";
import { showWarning } from "../notifications";
import { keepHandFocus } from "./cardKeyboard";
import { layOutHand } from "./fan";

/** What the player can do with a card now. */
export interface CardUse {
  /** Can be clicked and dragged. If the player has turned the hints off, on their turn that is every card */
  playable: boolean;
  /** Looks unsuitable. Without it a card that cannot be played looks as usual: it is not the player's turn */
  dimmed: boolean;
  /** Why it cannot be played, shown after a click */
  problem: string | null;
}

export interface HandView {
  /** Instead of the own hand: a player whose cards are not known */
  watched: { name: string; size: number } | null;
  /** In the order in which the cards are shown */
  hand: CardCode[];
  /** What an empty hand says; without it there is just an empty place */
  emptyText?: string;
  /** Cards of the hand that are shown somewhere else */
  away: CardCode[];
  createCard(card: CardCode): HTMLElement;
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
    if (!view.emptyText) return;
    const empty = document.createElement("div");
    empty.className = "hand-empty";
    empty.textContent = view.emptyText;
    handEl.appendChild(empty);
    return;
  }

  const shown = view.hand.filter((card) => !view.away.includes(card));
  layOutHand(handEl, shown.map((card) => createHandCard(card, view)));
}

function createHandCard(card: CardCode, view: HandView): HTMLElement {
  const { playable, dimmed, problem } = view.useOf(card);
  const el = view.createCard(card);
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
