// The games in the lobby: the list, and the page of the chosen one. The browser remembers the choice.

import { t } from "../i18n/i18n";
import { createCardElement } from "./cards";
import { setText, setVisible } from "./dom";
import { chosenModule, type GameModule, modules } from "./games";
import { renderLobbyFan } from "./lobbyView";
import { setState, state, statsIn } from "./state";

const STORAGE_KEY = "cardsgo_game";
/** Where the list and the page do not fit side by side: the same as in styles.css. */
const NARROW = "(max-width: 559px), (max-width: 720px) and (min-height: 561px)";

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

/** Chooses the game from the list. On a phone its page opens, and the Back button of the browser closes it. */
function openGame(kind: string): void {
  chooseGame(kind);
  if (state.gamePage || !matchMedia(NARROW).matches) return;
  history.pushState({ gamePage: true }, "");
  setState({ gamePage: true });
  document.getElementById("gameTitle")?.focus(); // the pressed button has disappeared
}

export function closeGamePage(): void {
  if (history.state?.gamePage) history.back(); // the rest is done by the listener of popstate
  else setState({ gamePage: false });
}

function gameCard({ kind, name, fan }: GameModule): HTMLButtonElement {
  const card = document.createElement("button");
  card.type = "button";
  card.className = "game-card";
  card.dataset.kind = kind;
  const picture = createCardElement(fan[fan.length - 1]);
  picture.setAttribute("aria-hidden", "true");
  const text = document.createElement("span");
  text.className = "game-card__text";
  const title = document.createElement("strong");
  title.textContent = t(name);
  const note = document.createElement("span");
  note.className = "game-card__note";
  text.append(title, note);
  card.append(picture, text);
  card.addEventListener("click", () => openGame(kind));
  return card;
}

/** Also called when the language changes: the letters on the cards depend on it. */
export function makeGameCards(): void {
  document.getElementById("gameChoiceButtons")?.replaceChildren(...modules.map(gameCard));
}

/** The rating of the player, and how many others look for an opponent. */
export function gameNote(kind: string): string {
  const searching = state.lobby?.searching[kind] ?? 0;
  const rating = t("game.result.rating", { rating: statsIn(kind).rating });
  return searching > 0 ? `${rating} · ${t("lobby.searching", { n: searching })}` : rating;
}

/** Makes the list and takes the last choice, unless this page no longer has that game. */
export function initGameChoice(): void {
  makeGameCards();
  setState({ gamePage: history.state?.gamePage === true }); // after a reload
  window.addEventListener("popstate", (event) => {
    const gamePage = event.state?.gamePage === true;
    const closed = state.gamePage && !gamePage;
    setState({ gamePage });
    if (closed) document.querySelector<HTMLElement>(`#gameChoiceButtons [data-kind="${state.chosenKind}"]`)?.focus();
  });
  const saved = localStorage.getItem(STORAGE_KEY);
  if (saved && modules.some((m) => m.kind === saved)) setState({ chosenKind: saved });
}

/** `visible`: the player can choose now, and is not searching or waiting for a friend. */
export function renderGameChoice(visible: boolean): void {
  const { kind, name } = chosenModule();
  setVisible("gameChoice", visible);
  markGameButton("gameChoiceButtons", kind);
  setText("searchGame", t(name));
  setText("gameTitle", t(name));
  setVisible("gameHead", visible);
  const lobby = document.getElementById("lobbySection");
  lobby?.classList.toggle("lobby--choosing", visible);
  lobby?.classList.toggle("lobby--page", visible && state.gamePage);
  document.querySelectorAll<HTMLElement>("#gameChoiceButtons .game-card").forEach((card) => {
    const note = card.querySelector(".game-card__note");
    const text = gameNote(card.dataset.kind ?? "");
    if (note && note.textContent !== text) note.textContent = text;
  });
  renderLobbyFan();
}
