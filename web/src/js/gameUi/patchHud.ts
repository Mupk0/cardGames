import type { GamePlayer } from "../../gameTypes";
import { t } from "../../i18n/i18n";
import { setAvatarPlayer } from "../timers";
import { missedTurnsText } from "./missedTurns";
import { fillRating } from "./playerRating";

export interface GameHudPatchSlice {
  currentPlayer: string | null;
  playerId: string;
  players: GamePlayer[];
  finished: boolean;
  winner: string | null;
  /** Missed in a row by this player */
  missedTurns: number;
  maxMissedTurns: number;
  watching: boolean;
}

/** Result of a finished game for the player. `loserId` is the `winner` field: the server puts the loser there, empty for a draw. */
export function gameResult(loserId: string | null, playerId: string): "draw" | "lost" | "won" {
  if (!loserId) return "draw";
  return loserId === playerId ? "lost" : "won";
}

const RESULT_TEXT = {
  draw: "game.statusDraw",
  lost: "game.statusYouLost",
  won: "game.statusYouWon",
} as const;

/** Whose turn it is, the missed turns, and how the game has ended. */
export function patchGameHudFromSlice(slice: GameHudPatchSlice): void {
  const nameOf = (id: string) => slice.players.find((p) => p.id === id)?.username || id;
  const bottomId = slice.watching ? (slice.players[0]?.id ?? "") : slice.playerId;
  const currentPlayerEl = document.getElementById("currentPlayer");
  if (currentPlayerEl) {
    if (slice.watching) {
      currentPlayerEl.textContent = nameOf(bottomId);
    } else if (slice.currentPlayer === slice.playerId) {
      currentPlayerEl.textContent = t("game.currentPlayerYou");
    } else {
      currentPlayerEl.textContent = slice.currentPlayer
        ? t("game.turnOf", { name: nameOf(slice.currentPlayer) })
        : t("game.waiting");
    }
  }
  const ratingEl = document.getElementById("watchedRating");
  if (ratingEl) fillRating(ratingEl, slice.watching ? slice.players[0]?.rating : undefined);
  const missedEl = document.getElementById("missedTurns");
  if (missedEl) {
    const watched = slice.players[0]?.offline ? "game.offline" : "watch.badge";
    missedEl.textContent = slice.finished ? "" : slice.watching ? t(watched) : missedTurnsText(slice.missedTurns, slice.maxMissedTurns);
  }
  const myAvatar = document.getElementById("myAvatar");
  if (myAvatar) {
    setAvatarPlayer(myAvatar, bottomId, nameOf(bottomId));
  }

  const statusEl = document.getElementById("gameStatus");
  const giveUpBtn = document.querySelector<HTMLButtonElement>("#giveUpBtn");
  if (statusEl) {
    statusEl.className = "info-value";
    if (slice.finished && slice.watching) {
      statusEl.textContent = t("watch.over");
    } else if (slice.finished) {
      const result = gameResult(slice.winner, slice.playerId);
      statusEl.textContent = t(RESULT_TEXT[result]);
      statusEl.classList.add(`status-${result}`);
      if (giveUpBtn) {
        giveUpBtn.disabled = true;
      }
    } else {
      statusEl.textContent = t("game.statusInProgress");
      statusEl.classList.add("status-progress");
      if (giveUpBtn) {
        giveUpBtn.disabled = false;
      }
    }
  }
}
