import type { CardCode, TableCards } from "../../gameTypes";
import { t } from "../../i18n/i18n";
import {
  canBeatAnyAttackCard,
  createCardElement,
  parseCard,
} from "../cards";
import { makeCardDraggable } from "../dragDrop";
import { showWarning } from "../notifications";
import { playCardFromHandUi } from "../handPlayAction";
import { keepHandFocus } from "./cardKeyboard";

export interface GameHandPatchSlice {
  hand: CardCode[];
  pendingAttacks: CardCode[];
  tableCardsToRender: TableCards;
  trumpSuit: string | null;
  finished: boolean;
  isMyAttackTurn: boolean;
  isMyDefendTurn: boolean;
}

/** Rebuild the local player's hand from a state slice. */
export function patchPlayerHandFromSlice(slice: GameHandPatchSlice): void {
  keepHandFocus(() => rebuildHand(slice));
}

function rebuildHand(slice: GameHandPatchSlice): void {
  const handEl = document.getElementById("hand");
  if (!handEl) return;

  handEl.innerHTML = "";

  if (slice.hand.length === 0) {
    const empty = document.createElement("div");
    empty.className = "hand-empty";
    empty.textContent = t("game.handEmpty");
    handEl.appendChild(empty);
    return;
  }

  slice.hand.forEach((card) => {
    if (slice.pendingAttacks && slice.pendingAttacks.includes(card)) {
      return;
    }

    const cardDiv = createCardElement(card, slice.trumpSuit);

    let canSelect = false;
    if (slice.isMyAttackTurn) {
      const allAttackCards = [
        ...(slice.pendingAttacks || []),
        ...Object.keys(slice.tableCardsToRender || {}),
      ];

      if (allAttackCards.length === 0) {
        canSelect = true;
      } else {
        const cardValue = parseCard(card).value;
        canSelect = allAttackCards.some((attackCard) => {
          const attackValue = parseCard(attackCard).value;
          return attackValue === cardValue;
        });
      }
    } else if (slice.isMyDefendTurn) {
      const undefendedAttackCards = Object.entries(slice.tableCardsToRender || {})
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
          cardDiv.classList.add("hand-card--unplayable");
        }
      } else {
        canSelect = true;
      }
    }

    if (!canSelect && (slice.isMyAttackTurn || slice.isMyDefendTurn)) {
      if (!cardDiv.classList.contains("hand-card--unplayable")) {
        cardDiv.classList.add("hand-card--muted");
      }
    }

    if ((!slice.isMyAttackTurn && !slice.isMyDefendTurn) || slice.finished) {
      cardDiv.classList.add("disabled");
    }

    makeCardDraggable(
      cardDiv,
      card,
      canSelect,
      slice.isMyAttackTurn,
      slice.isMyDefendTurn
    );

    cardDiv.onclick = () => {
      if (
        (slice.isMyAttackTurn || slice.isMyDefendTurn) &&
        !slice.finished &&
        canSelect
      ) {
        playCardFromHandUi(card);
      } else if (slice.isMyAttackTurn && !canSelect) {
        showWarning(t("hand.sameRankWarning"));
      } else if (slice.isMyDefendTurn && !canSelect) {
        showWarning(t("hand.cannotBeatAny"));
      }
    };
    cardDiv.setAttribute("aria-disabled", String(!canSelect || slice.finished));
    handEl.appendChild(cardDiv);
  });
}
