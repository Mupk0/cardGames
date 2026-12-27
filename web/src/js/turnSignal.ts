// Tells the player that it is their turn even if the game is in another tab: the page title changes, and
// a short sound is played if the player has turned it on.

import { t } from "../i18n/i18n";
import { state } from "./state";

const STORAGE_KEY = "cardsgo_turn_sound";

let myTurn = false;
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

/** Two short rising notes. */
function playSound(): void {
  if (!audio || audio.state !== "running" || !soundOn()) return;
  [660, 880].forEach((frequency, i) => {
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

/** Call when the game state, the player or the language changes. */
export function updateTurnSignal(): void {
  const { gameId, finished, currentPlayer } = state.gameState;
  const now = !!gameId && !finished && !!state.playerId && currentPlayer === state.playerId;
  document.title = t(now ? "app.yourTurnTitle" : "app.pageTitle");
  document.getElementById("gameSection")?.classList.toggle("my-turn", now); // the edge of the table glows
  if (now && !myTurn) playSound();
  myTurn = now;
}

/** The icon is crossed out by CSS. */
export function renderSoundButton(): void {
  const button = document.getElementById("turnSoundBtn");
  if (!button) return;
  button.setAttribute("aria-pressed", String(soundOn()));
}

export function toggleTurnSound(): void {
  localStorage.setItem(STORAGE_KEY, soundOn() ? "off" : "on");
  renderSoundButton();
  unlockAudio();
  playSound(); // a sample, silent if the sound has been turned off
}

export function initTurnSignal(): void {
  document.addEventListener("pointerdown", unlockAudio);
  document.addEventListener("keydown", unlockAudio);
  renderSoundButton();
}
