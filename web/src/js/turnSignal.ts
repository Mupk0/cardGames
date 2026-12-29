// Tells the player that a game has started and that it is their turn even if the game is in another tab: the page
// title changes, and a short sound is played if the player has turned it on.

import { t } from "../i18n/i18n";
import { notifyGameStarted } from "./gameNotice";
import { state } from "./state";

const STORAGE_KEY = "cardsgo_turn_sound";

/** The first turn comes together with the game: one sound is enough */
const START_SOUND_MS = 1500;

let myTurn = false;
/** A game has started, and the player has not looked at the page since */
let unseenGame = false;
let startSoundAt = -Infinity;
let audio: AudioContext | null = null;

function soundOn(): boolean {
  return localStorage.getItem(STORAGE_KEY) === "on";
}

/** Browsers allow sound only after the player has touched the page. */
function unlockAudio(): void {
  if (!soundOn() || typeof AudioContext === "undefined") return;
  audio ??= new AudioContext();
  if (audio.state === "suspended") void audio.resume().catch(() => {});
}

/** Short notes one after another. */
function playSound(notes: number[]): void {
  if (!audio || audio.state !== "running" || !soundOn()) return;
  notes.forEach((frequency, i) => {
    const start = audio!.currentTime + i * 0.14;
    const note = audio!.createOscillator();
    const volume = audio!.createGain();
    note.frequency.value = frequency;
    volume.gain.setValueAtTime(0.15, start);
    volume.gain.exponentialRampToValueAtTime(0.001, start + 0.25);
    note.connect(volume).connect(audio!.destination);
    note.start(start);
    note.stop(start + 0.25);
  });
}

const TURN_NOTES = [660, 880];
const START_NOTES = [523, 659, 784];

/** Call when a new game has started. `waited`: the player has been looking for it, and may look elsewhere now. */
export function signalNewGame(waited: boolean): void {
  if (document.hidden) unseenGame = true;
  if (document.hidden || waited) {
    playSound(START_NOTES);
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
  if (now && !myTurn && Date.now() - startSoundAt > START_SOUND_MS) playSound(TURN_NOTES);
  myTurn = now;
}

export function renderSoundButton(): void {
  const button = document.getElementById("turnSoundBtn");
  if (!button) return;
  button.setAttribute("aria-pressed", String(soundOn()));
}

export function toggleTurnSound(): void {
  localStorage.setItem(STORAGE_KEY, soundOn() ? "off" : "on");
  renderSoundButton();
  unlockAudio();
  playSound(TURN_NOTES); // a sample, silent if the sound has been turned off
}

export function initTurnSignal(): void {
  document.addEventListener("pointerdown", unlockAudio);
  document.addEventListener("keydown", unlockAudio);
  document.addEventListener("visibilitychange", () => {
    if (document.hidden || !unseenGame) return;
    unseenGame = false;
    updateTurnSignal();
  });
  renderSoundButton();
}
