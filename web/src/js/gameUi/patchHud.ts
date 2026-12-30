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

/** Whose turn it is, the missed turns, and whether the player can give up. */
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

  const giveUpBtn = document.querySelector<HTMLButtonElement>("#giveUpBtn");
  if (giveUpBtn) giveUpBtn.disabled = slice.finished && !slice.watching;
}
