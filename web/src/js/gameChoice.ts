// The games in the lobby: the list, and the page of the chosen one. The Back button of the browser closes the page.

import { t } from "../i18n/i18n";
import { setText, setVisible } from "./dom";
import { chosenModule, type GameModule, modules } from "./games";
import { dealFan, drawPoster, renderLobbyFan } from "./lobbyView";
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

/** The button of a game in a list, as a strip of its colour, with a note and a large number. */
export function gameBand(module: GameModule, onClick: () => void, number = "", text = ""): HTMLButtonElement {
  const band = document.createElement("button");
  band.type = "button";
  band.className = "band";
  band.dataset.kind = module.kind;
  const [title, figure, note] = [posterTitle(module), number, text].map((content, i) => {
    const part = document.createElement(i === 2 ? "span" : "strong");
    part.textContent = content;
    return part;
  });
  title.className = "poster-title band__title";
  figure.className = "poster-title band__figure";
  figure.dataset.figure = "";
  note.className = "band__note";
  note.dataset.note = "";
  band.append(title, figure, note);
  band.addEventListener("click", onClick);
  return band;
}

/** Changes the note on every button of a list. */
export function setGameNotes(listId: string, noteOf: (kind: string) => string): void {
  document.querySelectorAll<HTMLElement>(`#${listId} [data-kind]`).forEach((card) => {
    const note = card.querySelector("[data-note]");
    const text = noteOf(card.dataset.kind ?? "");
    if (note && note.textContent !== text) note.textContent = text;
  });
}

/** The poster of a game in the lobby. */
function posterButton(module: GameModule, onClick: () => void): HTMLButtonElement {
  const poster = document.createElement("button");
  poster.type = "button";
  poster.className = "poster";
  poster.dataset.kind = module.kind;
  const art = document.createElement("span");
  art.className = "poster-art";
  art.setAttribute("aria-hidden", "true");
  drawPoster(art, module);
  const title = document.createElement("strong");
  title.className = "poster-title";
  title.textContent = posterTitle(module);
  const note = document.createElement("span");
  note.className = "poster__note";
  const word = document.createElement("span");
  word.className = "poster__alias";
  word.textContent = module.sign ? `${t(module.sign.word)} · ` : "";
  const text = document.createElement("span");
  text.dataset.note = "";
  note.append(word, text);
  poster.append(art, title, note);
  poster.addEventListener("click", onClick);
  return poster;
}

/** The short name of a game, as on its poster. */
export const posterTitle = ({ sign, name }: GameModule) => t(sign?.title ?? name);

/** Also called when the language changes: the letters on the cards depend on it. */
export function makeGameCards(): void {
  document.getElementById("gameChoiceButtons")?.replaceChildren(
    ...modules.map((module) =>
      posterButton(module, () => {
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

/** `visible`: the player can choose now, and is not searching; `inviting`: the poster stays while a friend is awaited. */
export function renderGameChoice(visible: boolean, inviting = false): void {
  const module = (inviting && modules.find((m) => m.kind === state.invite?.kind)) || chosenModule(); // a friend may have chosen another one
  const { kind, name, slogan } = module;
  setVisible("gameChoice", visible && !state.gamePage);
  setText("searchGame", t(name));
  setText("gameTitle", posterTitle(module));
  setText("gameSlogan", t(slogan));
  const page = visible && state.gamePage;
  setVisible("gameHead", page);
  setVisible("gameTitle", page || inviting);
  setVisible("gameAbout", page);
  setVisible("gameStats", !state.guest);
  setVisible("gameGuestNote", state.guest);
  const { rating, wins, losses } = statsIn(kind);
  setText("pageRating", String(rating));
  setText("pageWins", String(wins));
  setText("pageLosses", String(losses));
  if (page && !pageShown) dealFan("lobbyFan");
  pageShown = page;
  const lobby = document.getElementById("lobbySection");
  if (lobby) lobby.dataset.kind = kind;
  lobby?.classList.toggle("lobby--choosing", visible && !state.gamePage);
  setGameNotes("gameChoiceButtons", gameNote);
  renderLobbyFan();
}
