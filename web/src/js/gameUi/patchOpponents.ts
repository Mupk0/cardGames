import type { CardCode, GamePlayer } from "../../gameTypes";
import { cardCount, t } from "../../i18n/i18n";
import { createCardElement, createFaceDownCardElement } from "../cards";
import { setAvatarPlayer, updateTurnTimeDisplay } from "../timers";
import { withOpponentMotion } from "./cardMotion";
import { fillRating } from "./playerRating";
import { shouldApplySlice } from "./sliceCache";

export interface OpponentsPatchSlice {
  /** With the sizes of the hands as they are shown: without the cards that are on the table already */
  players: GamePlayer[];
  /** The player at the bottom, who is not among the opponents */
  playerId: string;
  /** By the id of the player: a text instead of the number of cards, and the cards if they lie open */
  notes?: Record<string, string>;
  openHands?: Record<string, CardCode[]> | null;
}

/** Shows the opponents if anything about them has changed. Call after the table: their cards may go there. */
export function renderOpponents(slice: OpponentsPatchSlice, game: { gameId: string | null; deckSize: number }): void {
  if (!shouldApplySlice("opponents", slice)) return;
  withOpponentMotion(game, () => patchOpponentsHandsFromSlice(slice));
  updateTurnTimeDisplay(); // the avatars are new
}

/** Rebuild opponent panels (names + face-down hand) from a state slice. */
function patchOpponentsHandsFromSlice(slice: OpponentsPatchSlice): void {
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
    const rating = document.createElement("div");
    rating.className = "player-rating";
    fillRating(rating, opponent.rating);
    const title = document.createElement("div");
    title.className = "player-title";
    title.append(opponentName, rating);

    const count = document.createElement("div");
    count.className = "player-note";
    const handSize = opponent.hand_size ?? 0;

    // Instead of the number and not next to it: there is no room on a phone, and the cards are in sight
    count.textContent = opponent.offline ? t("game.offline") : (slice.notes?.[opponent.id] ?? cardCount(handSize));
    count.classList.toggle("player-note--warning", !!opponent.offline);

    text.append(title, count);

    const cards = document.createElement("div");
    cards.className = "opponent-hand";
    cards.style.setProperty("--gaps", String(Math.max(1, handSize - 1)));
    const open = slice.openHands?.[opponent.id];
    cards.append(...(open?.map((card) => createCardElement(card)) ?? Array.from({ length: handSize }, createFaceDownCardElement)));

    const plate = document.createElement("div");
    plate.className = "player-plate";
    plate.append(avatar, text);

    opponentDiv.append(plate, cards);
    opponentsContainer.appendChild(opponentDiv);
  });
}
