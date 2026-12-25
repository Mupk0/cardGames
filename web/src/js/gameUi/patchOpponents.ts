import type { GamePlayer } from "../../gameTypes";
import { tc } from "../../i18n/i18n";
import { createFaceDownCardElement } from "../cards";
import { setAvatarPlayer } from "../timers";

export interface OpponentsPatchSlice {
  players: GamePlayer[];
  playerId: string;
  attackerId: string | null;
  pendingAttacksCount: number;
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

    const name = opponent.username || opponent.id;
    const avatar = document.createElement("div");
    avatar.className = "player-avatar";
    setAvatarPlayer(avatar, opponent.id, name);

    const text = document.createElement("div");
    text.className = "opponent-text";
    const opponentName = document.createElement("div");
    opponentName.className = "player-name";
    opponentName.textContent = name;

    const cardCount = document.createElement("div");
    cardCount.className = "player-note";
    let handSize = opponent.hand_size !== undefined ? opponent.hand_size : 0;

    if (slice.attackerId === opponent.id) {
      handSize = Math.max(0, handSize - slice.pendingAttacksCount);
    }

    cardCount.textContent = tc(
      "opponent.cardCountOne",
      "opponent.cardCountOther",
      handSize,
      { n: handSize }
    );

    text.append(opponentName, cardCount);

    const cards = document.createElement("div");
    cards.className = "opponent-hand";
    cards.style.setProperty("--gaps", String(Math.max(1, handSize - 1)));
    for (let i = 0; i < handSize; i++) {
      cards.appendChild(createFaceDownCardElement());
    }

    opponentDiv.append(avatar, text, cards);
    opponentsContainer.appendChild(opponentDiv);
  });
}
