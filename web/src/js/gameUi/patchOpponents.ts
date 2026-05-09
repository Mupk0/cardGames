import type { CardCode, GamePlayer } from "../../gameTypes";
import { tc } from "../../i18n/i18n";
import { createFaceDownCardElement } from "../cards";

export interface OpponentsPatchSlice {
  players: GamePlayer[];
  playerId: string;
  attackerId: string | null;
  pendingAttacks: CardCode[];
}

/** Rebuild opponent panels (names + face-down hand) from a state slice. */
export function patchOpponentsHandsFromSlice(slice: OpponentsPatchSlice): void {
  const opponentsContainer = document.getElementById("opponentsContainer");
  if (!opponentsContainer) return;

  opponentsContainer.innerHTML = "";

  if (!slice.players || slice.players.length === 0) {
    return;
  }

  const opponents = slice.players.filter((p) => p.id !== slice.playerId);

  if (opponents.length === 0) {
    opponentsContainer.classList.add("hidden");
    return;
  }

  opponentsContainer.classList.remove("hidden");

  opponents.forEach((opponent) => {
    const opponentDiv = document.createElement("div");
    opponentDiv.className = "opponent-panel";

    const opponentHeader = document.createElement("div");
    opponentHeader.className = "opponent-header";

    const opponentName = document.createElement("div");
    opponentName.className = "opponent-name";
    opponentName.textContent = opponent.username || opponent.id;

    const cardCount = document.createElement("div");
    cardCount.className = "opponent-count";
    let handSize = opponent.hand_size !== undefined ? opponent.hand_size : 0;

    if (
      slice.attackerId === opponent.id &&
      slice.pendingAttacks &&
      slice.pendingAttacks.length > 0
    ) {
      handSize = Math.max(0, handSize - slice.pendingAttacks.length);
    }

    cardCount.textContent = tc(
      "opponent.cardCountOne",
      "opponent.cardCountOther",
      handSize,
      { n: handSize }
    );

    opponentHeader.appendChild(opponentName);
    opponentHeader.appendChild(cardCount);
    opponentDiv.appendChild(opponentHeader);

    const cardsContainer = document.createElement("div");
    cardsContainer.className = "hand-container opponent-hand";

    const displayedHandSize = handSize;
    for (let i = 0; i < displayedHandSize; i++) {
      const faceDownCard = createFaceDownCardElement();
      faceDownCard.classList.add("opponent-face-down");
      cardsContainer.appendChild(faceDownCard);
    }

    opponentDiv.appendChild(cardsContainer);
    opponentsContainer.appendChild(opponentDiv);
  });
}
