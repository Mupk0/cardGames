import type { CardCode, TableCards } from "../../gameTypes";
import { t } from "../../i18n/i18n";
import {
  canBeatAnyAttackCard,
  createCardElement,
  createFaceDownCardElement,
  sortCards,
} from "../cards";
import { setText } from "../dom";
import { makeCardDraggable } from "../dragDrop";
import { showWarning } from "../notifications";
import { playCard } from "../game";
import { keepHandFocus } from "./cardKeyboard";
import { layOutHand } from "./fan";
import { attackProblem } from "./playerTurn";

export interface GameHandPatchSlice {
  hand: CardCode[];
  pendingAttacks: CardCode[];
  tableCards: TableCards;
  trumpSuit: string | null;
  finished: boolean;
  defenderHandSize: number;
  canThrowIn: boolean;
  isMyAttackTurn: boolean;
  isMyDefendTurn: boolean;
  /** Instead of the own hand: a player whose cards are not known */
  watched: { name: string; size: number } | null;
}

/** Rebuild the local player's hand from a state slice. */
export function patchPlayerHandFromSlice(slice: GameHandPatchSlice): void {
  keepHandFocus(() => rebuildHand(slice));
}

function rebuildHand(slice: GameHandPatchSlice): void {
  const handEl = document.getElementById("hand");
  if (!handEl) return;

  handEl.innerHTML = "";
  const { watched } = slice;
  setText("hand-heading", watched ? t("watch.hand", { name: watched.name, n: watched.size }) : t("game.yourHandHeading"));
  if (watched) {
    layOutHand(handEl, Array.from({ length: watched.size }, createFaceDownCardElement));
    return;
  }

  if (slice.hand.length === 0) {
    const empty = document.createElement("div");
    empty.className = "hand-empty";
    empty.textContent = t("game.handEmpty");
    handEl.appendChild(empty);
    return;
  }

  const cards: HTMLElement[] = [];
  sortCards(slice.hand, slice.trumpSuit).forEach((card) => {
    if (slice.pendingAttacks && slice.pendingAttacks.includes(card)) {
      return;
    }

    const cardDiv = createCardElement(card, slice.trumpSuit);

    let canSelect = false;
    const attacking = slice.isMyAttackTurn || slice.canThrowIn;
    const problem = attacking ? attackProblem(card, slice) : null;
    if (attacking) {
      canSelect = !problem;
    } else if (slice.isMyDefendTurn) {
      const undefendedAttackCards = Object.entries(slice.tableCards || {})
        .filter(([, defendCard]) => !defendCard)
        .map(([attackCard]) => attackCard);

      if (undefendedAttackCards.length > 0) {
        const canBeatAny = canBeatAnyAttackCard(
          card,
          undefendedAttackCards,
          slice.trumpSuit
        );
        if (canBeatAny) {
          canSelect = true;
        } else {
          canSelect = false;
        }
      } else {
        canSelect = true;
      }
    }

    if ((slice.isMyAttackTurn || slice.isMyDefendTurn) && !slice.finished) {
      cardDiv.classList.add(canSelect ? "hand-card--playable" : "hand-card--dimmed");
    } else if (canSelect && !slice.finished) {
      cardDiv.classList.add("hand-card--playable"); // to throw in; the others wait for my turn as usual
    }

    makeCardDraggable(
      cardDiv,
      card,
      canSelect,
      attacking,
      slice.isMyDefendTurn
    );

    cardDiv.onclick = () => {
      if (
        (attacking || slice.isMyDefendTurn) &&
        !slice.finished &&
        canSelect
      ) {
        void playCard(card);
      } else if (slice.isMyAttackTurn && problem) {
        showWarning(t(problem.key, problem.params));
      } else if (slice.isMyDefendTurn && !canSelect) {
        showWarning(t("hand.cannotBeatAny"));
      }
    };
    cardDiv.setAttribute("aria-disabled", String(!canSelect || slice.finished));
    cards.push(cardDiv);
  });
  layOutHand(handEl, cards);
}
