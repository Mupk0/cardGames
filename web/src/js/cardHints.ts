// The setting that shows which cards of the hand can be played now. It is on until the player turns it off, and is
// kept in the browser. Without it all cards look the same on the player's turn, and a wrong one is only refused.

import { setState, state } from "./state";

const STORAGE_KEY = "cardsgo_card_hints";

function apply(on: boolean): void {
  setState({ cardHints: on });
  document.getElementById("cardHintsBtn")?.setAttribute("aria-pressed", String(on));
}

export function initCardHints(): void {
  apply(localStorage.getItem(STORAGE_KEY) !== "off");
}

export function toggleCardHints(): void {
  const on = !state.cardHints;
  localStorage.setItem(STORAGE_KEY, on ? "on" : "off");
  apply(on);
}
