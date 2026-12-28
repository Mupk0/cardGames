// The choice of game in the lobby. The browser remembers it.

import { t } from "../i18n/i18n";
import { setText, setVisible } from "./dom";
import { chosenModule, modules } from "./games";
import { setState, state } from "./state";

const STORAGE_KEY = "cardsgo_game";

export function chooseGame(kind: string): void {
  if (kind === state.chosenKind) return;
  localStorage.setItem(STORAGE_KEY, kind);
  setState({ chosenKind: kind });
}

/** A button with the name of every game. */
export function gameButtons(choose: (kind: string) => void): HTMLButtonElement[] {
  return modules.map(({ kind, name }) => {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.kind = kind;
    button.dataset.i18n = name;
    button.textContent = t(name);
    button.addEventListener("click", () => choose(kind));
    return button;
  });
}

export function markGameButton(containerId: string, kind: string): void {
  document.querySelectorAll<HTMLElement>(`#${containerId} button`).forEach((button) => {
    button.setAttribute("aria-pressed", String(button.dataset.kind === kind));
  });
}

/** Makes the buttons and takes the last choice, unless this page no longer has that game. */
export function initGameChoice(): void {
  document.getElementById("gameChoiceButtons")?.replaceChildren(...gameButtons(chooseGame));
  const saved = localStorage.getItem(STORAGE_KEY);
  if (saved && modules.some((m) => m.kind === saved)) setState({ chosenKind: saved });
}

/** `visible`: the player can choose now, and is not searching or waiting for a friend. */
export function renderGameChoice(visible: boolean): void {
  const { kind, name } = chosenModule();
  setVisible("gameChoice", visible);
  markGameButton("gameChoiceButtons", kind);
  setText("searchGame", t(name));
}
