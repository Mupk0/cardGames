// Settings for players who see badly: moves are read aloud, and every suit has its own colour.
// They are kept in the browser and changed in the player's menu.

import { getLocale, t } from "../i18n/i18n";
import { setText } from "./dom";

const SPEECH_KEY = "cardsgo_speech";
const COLORS_KEY = "cardsgo_four_colors";

const isOn = (key: string) => localStorage.getItem(key) === "on";
const canSpeak = () => "speechSynthesis" in window;

function render(): void {
  document.documentElement.classList.toggle("four-colors", isOn(COLORS_KEY));
  document.getElementById("fourColorsBtn")?.setAttribute("aria-pressed", String(isOn(COLORS_KEY)));
  const speech = document.getElementById("speechBtn");
  speech?.setAttribute("aria-pressed", String(isOn(SPEECH_KEY)));
  speech?.classList.toggle("hidden", !canSpeak());
}

export function initAccessibility(): void {
  render();
  // Phones allow speech only after the player has touched the page
  const unlock = () => {
    if (canSpeak() && isOn(SPEECH_KEY)) speechSynthesis.speak(new SpeechSynthesisUtterance(""));
  };
  document.addEventListener("pointerdown", unlock, { once: true });
}

export function toggleFourColors(): void {
  localStorage.setItem(COLORS_KEY, isOn(COLORS_KEY) ? "off" : "on");
  render();
}

export function toggleSpeech(): void {
  const on = !isOn(SPEECH_KEY);
  localStorage.setItem(SPEECH_KEY, on ? "on" : "off");
  render();
  if (on) speak(t("access.speechOn")); // a sample
  else if (canSpeak()) speechSynthesis.cancel();
}

/** Reads the text aloud if the player has asked for it. */
export function speak(text: string): void {
  if (!text || !isOn(SPEECH_KEY) || !canSpeak()) return;
  const utterance = new SpeechSynthesisUtterance(text);
  utterance.lang = getLocale() === "ru" ? "ru-RU" : "en-US";
  speechSynthesis.speak(utterance);
}

/** Tells it to the player's screen reader. Nothing is shown. */
export function announce(text: string): void {
  if (text) setText("announcer", text);
}
