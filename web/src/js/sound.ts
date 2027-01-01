// Sounds and vibration. All of them are off until the player turns them on in the settings, and the choice is kept
// in the browser. The sounds are made here, so there are no files to load.

import type { MotionPlan } from "./gameUi/cardMotion";

const TURN_KEY = "cardsgo_turn_sound";
const CARDS_KEY = "cardsgo_card_sounds";
const VIBRATION_KEY = "cardsgo_vibration";

const isOn = (key: string) => localStorage.getItem(key) === "on";
/** Browsers of computers have the function too, but nothing to vibrate with. Safari does not have it. */
const canVibrate = () => typeof navigator.vibrate === "function" && matchMedia("(pointer: coarse)").matches;

let audio: AudioContext | null = null;

/** Browsers allow sound only after the player has touched the page. */
function unlockAudio(): void {
  if (!(isOn(TURN_KEY) || isOn(CARDS_KEY)) || typeof AudioContext === "undefined") return;
  audio ??= new AudioContext();
  if (audio.state === "suspended") void audio.resume().catch(() => {});
}

const running = (key: string) => (audio?.state === "running" && isOn(key) ? audio : null);

/** Short notes one after another, about a turn or a new game. */
export function playNotes(notes: number[]): void {
  const ctx = running(TURN_KEY);
  if (!ctx) return;
  notes.forEach((frequency, i) => {
    const start = ctx.currentTime + i * 0.14;
    const note = ctx.createOscillator();
    const volume = ctx.createGain();
    note.frequency.value = frequency;
    volume.gain.setValueAtTime(0.15, start);
    volume.gain.exponentialRampToValueAtTime(0.001, start + 0.25);
    note.connect(volume).connect(ctx.destination);
    note.start(start);
    note.stop(start + 0.25);
  });
}

type CardSound = "slide" | "put";
/** The pitch and the volume of the noise, and how long it lasts in seconds */
const CARD_SOUNDS = { slide: { pitch: 3200, volume: 0.12, length: 0.09 }, put: { pitch: 900, volume: 0.45, length: 0.06 } };

let noise: AudioBuffer | null = null;

function noiseOf(ctx: AudioContext): AudioBuffer {
  if (noise) return noise;
  noise = ctx.createBuffer(1, Math.ceil(ctx.sampleRate * 0.1), ctx.sampleRate);
  const samples = noise.getChannelData(0);
  for (let i = 0; i < samples.length; i++) samples[i] = Math.random() * 2 - 1;
  return noise;
}

/** A card slides over the table or is put on the table, `delay` milliseconds from now. */
export function playCard(sound: CardSound, delay = 0): void {
  const ctx = running(CARDS_KEY);
  if (!ctx) return;
  const { pitch, volume, length } = CARD_SOUNDS[sound];
  const start = ctx.currentTime + delay / 1000;
  const source = ctx.createBufferSource();
  const filter = ctx.createBiquadFilter();
  const gain = ctx.createGain();
  source.buffer = noiseOf(ctx);
  filter.type = "bandpass";
  filter.frequency.value = pitch * (0.9 + Math.random() * 0.2); // no two cards sound the same
  gain.gain.setValueAtTime(volume, start);
  gain.gain.exponentialRampToValueAtTime(0.001, start + length);
  source.connect(filter).connect(gain).connect(ctx.destination);
  source.start(start);
  source.stop(start + length);
}

export function vibrate(pattern: number | number[]): void {
  if (canVibrate() && isOn(VIBRATION_KEY)) navigator.vibrate(pattern);
}

/** Which sounds a move makes: the cards that leave the deck or the table slide, and those that come to the table are put on it. */
export function soundsOf(plan: MotionPlan, wasSelected: readonly string[]): { slides: number; puts: number; minePut: boolean } {
  // The cards selected before have been put on the table already
  const mine = plan.mine.filter((card) => !wasSelected.includes(card)).length;
  return {
    slides: plan.drawn.length + plan.returned.length + plan.discarded.length + plan.taken.length,
    puts: plan.played.length + mine,
    minePut: mine > 0,
  };
}

/** `step` is the time between the cards and `flight` how long each of them moves, in milliseconds. */
export function playMove(plan: MotionPlan, wasSelected: readonly string[], step: number, flight: number): void {
  const { slides, puts, minePut } = soundsOf(plan, wasSelected);
  for (let i = 0; i < Math.min(slides, 8); i++) playCard("slide", i * step);
  for (let i = 0; i < puts; i++) playCard("put", flight * 0.8 + i * step);
  if (minePut) vibrate(12);
}

function render(): void {
  for (const [id, key] of [["turnSoundBtn", TURN_KEY], ["cardSoundsBtn", CARDS_KEY], ["vibrationBtn", VIBRATION_KEY]]) {
    document.getElementById(id)?.setAttribute("aria-pressed", String(isOn(key)));
  }
  document.getElementById("vibrationBtn")?.classList.toggle("hidden", !canVibrate());
}

function toggle(key: string): void {
  localStorage.setItem(key, isOn(key) ? "off" : "on");
  render();
  unlockAudio();
}

export const TURN_NOTES = [660, 880];

// Each of them gives a sample; nothing is heard or felt if it has been turned off
export function toggleTurnSound(): void {
  toggle(TURN_KEY);
  playNotes(TURN_NOTES);
}

export function toggleCardSounds(): void {
  toggle(CARDS_KEY);
  playCard("slide");
  playCard("put", 150);
}

export function toggleVibration(): void {
  toggle(VIBRATION_KEY);
  vibrate(80);
}

export function initSound(): void {
  document.addEventListener("pointerdown", unlockAudio);
  document.addEventListener("keydown", unlockAudio);
  render();
}
