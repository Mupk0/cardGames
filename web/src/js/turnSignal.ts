// Tells the player that a game has started and that it is their turn even if the game is in another tab: the page
// title changes, and there is a short sound or vibration if the player has turned it on.

import { t } from "../i18n/i18n";
import { notifyGameStarted } from "./gameNotice";
import { playNotes, TURN_NOTES, vibrate } from "./sound";
import { state } from "./state";

/** The first turn comes together with the game: one sound is enough */
const START_SOUND_MS = 1500;

let myTurn = false;
/** A game has started, and the player has not looked at the page since */
let unseenGame = false;
let startSoundAt = -Infinity;

const START_NOTES = [523, 659, 784];

/** Call when a new game has started. `waited`: the player has been looking for it, and may look elsewhere now. */
export function signalNewGame(waited: boolean): void {
  if (document.hidden) unseenGame = true;
  if (document.hidden || waited) {
    playNotes(START_NOTES);
    vibrate([80, 60, 80]);
    startSoundAt = Date.now();
  }
  void notifyGameStarted();
}

/** Call when the game state, the player or the language changes. */
export function updateTurnSignal(): void {
  const { gameId, finished, currentPlayer } = state.gameState;
  const now = !!gameId && !finished && !!state.playerId && currentPlayer === state.playerId;
  document.title = t(now ? "app.yourTurnTitle" : unseenGame && gameId ? "app.gameStartedTitle" : "app.pageTitle");
  document.getElementById("gameSection")?.classList.toggle("my-turn", now); // the edge of the table glows
  if (now && !myTurn && Date.now() - startSoundAt > START_SOUND_MS) {
    playNotes(TURN_NOTES);
    vibrate(80);
  }
  myTurn = now;
}

export function initTurnSignal(): void {
  document.addEventListener("visibilitychange", () => {
    if (document.hidden || !unseenGame) return;
    unseenGame = false;
    updateTurnSignal();
  });
}
