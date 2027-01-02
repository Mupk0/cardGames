// The setting of the effects: the transitions between the screens and the decorations of the games. They are on until the
// player turns them off, and the choice is kept in the browser. The cards move without them too: that shows what has
// happened. No effect may hold up a move: nothing waits for its end, and it lets clicks through.

import { motionAllowed } from "./dom";

const STORAGE_KEY = "cardsgo_effects";

let on = true;

function apply(value: boolean): void {
  on = value;
  document.getElementById("effectsBtn")?.setAttribute("aria-pressed", String(on));
}

export function initEffects(): void {
  apply(localStorage.getItem(STORAGE_KEY) !== "off");
}

export function toggleEffects(): void {
  localStorage.setItem(STORAGE_KEY, on ? "off" : "on");
  apply(!on);
}

/** False also if nobody sees the page, or the system asks for less motion. */
export const effectsAllowed = (): boolean => on && motionAllowed();
