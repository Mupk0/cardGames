// The games in the lobby: the list, and the page of the chosen one. The Back button of the browser closes the page.

import { t } from "../i18n/i18n";
import { setText, setVisible } from "./dom";
import { chosenModule, type GameModule, modules } from "./games";
import { dealFan, renderLobbyFan } from "./lobbyView";
import { setState, state, statsIn } from "./state";

const STORAGE_KEY = "cardsgo_game";

function chooseGame(kind: string): void {
  if (kind === state.chosenKind) return;
  localStorage.setItem(STORAGE_KEY, kind);
  setState({ chosenKind: kind });
}

/** Opens the page of the game. */
export function openGame(kind: string): void {
  chooseGame(kind);
  if (state.gamePage) return;
  history.pushState({ gamePage: true }, "");
  setState({ gamePage: true });
}

export function closeGamePage(): void {
  if (history.state?.gamePage) history.back(); // the rest is done by the listener of popstate
  else setState({ gamePage: false });
}

/** The button of a game in a list, with a note that the list fills in. */
export function gameCard({ kind, name, fan, createCard }: GameModule, onClick: () => void): HTMLButtonElement {
  const card = document.createElement("button");
  card.type = "button";
  card.className = "game-card";
  card.dataset.kind = kind;
  const picture = createCard(fan[fan.length - 1]);
  picture.setAttribute("aria-hidden", "true");
  const text = document.createElement("span");
  text.className = "game-card__text";
  const title = document.createElement("strong");
  title.textContent = t(name);
  const note = document.createElement("span");
  note.className = "game-card__note";
  text.append(title, note);
  card.append(picture, text);
  card.addEventListener("click", onClick);
  return card;
}

/** Changes the note on every button of a list. */
export function setGameNotes(listId: string, noteOf: (kind: string) => string): void {
  document.querySelectorAll<HTMLElement>(`#${listId} .game-card`).forEach((card) => {
    const note = card.querySelector(".game-card__note");
    const text = noteOf(card.dataset.kind ?? "");
    if (note && note.textContent !== text) note.textContent = text;
  });
}

/** Also called when the language changes: the letters on the cards depend on it. */
export function makeGameCards(): void {
  document.getElementById("gameChoiceButtons")?.replaceChildren(
    ...modules.map((module) =>
      gameCard(module, () => {
        openGame(module.kind);
        document.getElementById("gameTitle")?.focus(); // the pressed button has disappeared
      }),
    ),
  );
}

/** The rating of the player, which guests do not have. */
export function gameNote(kind: string): string {
  return state.guest ? t("guest.gameNote") : t("game.result.rating", { rating: statsIn(kind).rating });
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

/** Whether the page of the game is on the screen */
let pageShown = false;

/** `visible`: the player can choose now, and is not searching or waiting for a friend. */
export function renderGameChoice(visible: boolean): void {
  const { name } = chosenModule();
  setVisible("gameChoice", visible && !state.gamePage);
  setText("searchGame", t(name));
  setText("gameTitle", t(name));
  const page = visible && state.gamePage;
  setVisible("gameHead", page);
  if (page && !pageShown) dealFan("lobbyFan");
  pageShown = page;
  const lobby = document.getElementById("lobbySection");
  lobby?.classList.toggle("lobby--choosing", visible && !state.gamePage);
  setGameNotes("gameChoiceButtons", gameNote);
  renderLobbyFan();
}
