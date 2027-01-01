// Watching the games of other players: the kinds of games, the list of one kind, then the table without the cards in the
// hands. On a wide window the kinds and the list are next to each other.

import type { Incoming, ServerTableState } from "../gameTypes";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES, type GamesMessage, type ListedGame } from "../wsproto/messages.gen";
import { focusLobby, isWide, setDialogOpen, setText, setVisible } from "./dom";
import { applyGameState } from "./gameMessage";
import { gameBand, openGame, posterTitle, setGameNotes } from "./gameChoice";
import { chosenModule, gameChanged, modules } from "./games";
import { dismissGameResult, showGameResult } from "./gameUi/gameResult";
import { reportNews } from "./gameUi/moveNews";
import { showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { batch, currentScreen, emptyGameState, setState, state } from "./state";
import { formatGameTime, startGameTimer, stopGameTimer } from "./timers";

/** null while the server has not answered */
let games: ListedGame[] | null = null;
/** How many games of every kind are played; more than the list has if there are many */
let counts: Record<string, number> = {};
let isOpen = false;
/** The kind whose list is open, or null while the player chooses one */
let picked: string | null = null;
/** The list was opened from the page of its game, so the Back button of the browser leads there */
let fromGamePage = false;
/** The browser has an entry of ours in its history, for its Back button */
let inHistory = false;
/** The game that the player has chosen; messages about others are late */
let chosen = "";

/** `kind`: open the list of this game at once. */
export function openWatchList(kind?: string): void {
  isOpen = true;
  makeBands();
  if (kind) pickKind(kind);
  fromGamePage = !!kind;
  refreshWatchList();
}

export function closeWatchList(): void {
  isOpen = false;
  games = null;
  picked = null;
  if (inHistory) {
    inHistory = false;
    history.back();
  }
  renderWatchList();
}

/** They are made every time: the names depend on the language. */
function makeBands(): void {
  const bands = modules.map((module) =>
    gameBand(module, () => {
      pickKind(module.kind);
      renderWatchList();
      if (!isWide()) document.getElementById("watchGame")?.focus(); // the pressed button has disappeared
    }),
  );
  document.getElementById("watchKinds")?.replaceChildren(...bands);
}

function pickKind(kind: string): void {
  picked = kind;
  if (isWide() || inHistory) return;
  history.pushState({ ...history.state, watchKind: kind }, "");
  inHistory = true;
}

/** Back from the list of one game to all of them. */
export function showWatchKinds(): void {
  fromGamePage = false;
  if (inHistory) history.back(); // the rest is done by the listener of popstate
  else leaveKind();
}

function leaveKind(): void {
  const left = picked;
  picked = null;
  renderWatchList();
  document.querySelector<HTMLElement>(`#watchKinds [data-kind="${left}"]`)?.focus();
}

export function initWatchList(): void {
  window.addEventListener("popstate", () => {
    if (!inHistory) return;
    inHistory = false;
    if (fromGamePage) closeWatchList();
    else leaveKind();
  });
}

/** Closes the list and opens the page of the game that it shows. */
export function openWatchedKind(): void {
  const kind = shownKind();
  if (inHistory && !state.gamePage) {
    // Going back in the history takes time, and would then close the page of the game
    inHistory = false;
    history.replaceState({ gamePage: true }, "");
    setState({ gamePage: true });
  }
  closeWatchList();
  openGame(kind);
}

function shownKind(): string {
  return picked ?? chosenModule().kind;
}

export function refreshWatchList(): void {
  games = null;
  if (!sendMessage({ type: CLIENT_MESSAGE_TYPES.LIST_GAMES })) {
    closeWatchList();
    showWarning(t("invite.offline"));
    return;
  }
  renderWatchList();
}

export function handleGames(data: Incoming<GamesMessage>): void {
  if (!isOpen) return;
  games = data.games ?? [];
  counts = data.count_by_kind ?? countGames(games); // the server may be older than this page
  renderWatchList();
}

function countGames(list: ListedGame[]): Record<string, number> {
  const result: Record<string, number> = {};
  for (const { kind } of list) result[kind] = (result[kind] ?? 0) + 1;
  return result;
}

/** The whole row is the button. */
function gameRow(game: ListedGame): HTMLLIElement[] {
  const module = modules.find((m) => m.kind === game.kind);
  if (!module) return []; // the server is newer than this page
  const row = document.createElement("li");
  row.className = "watch-row";
  const button = document.createElement("button");
  button.type = "button";
  const action = document.createElement("span");
  action.className = "visually-hidden";
  action.textContent = t("watch.start");
  button.append(action);
  button.addEventListener("click", () => watchGame(game.game_id));
  for (const { username, rating } of game.players) {
    const name = document.createElement("strong");
    name.textContent = username;
    const points = document.createElement("span");
    points.className = "watch-row__rating";
    points.textContent = String(rating);
    button.append(name, points);
  }
  const note = document.createElement("span");
  note.className = "watch-row__note";
  note.textContent = t(module.watchNote, { time: formatGameTime(game.elapsed_time), n: game.deck_size });
  button.append(note);
  row.append(button);
  return [row];
}

/** Also called when the language changes. */
export function renderWatchList(): void {
  const kind = shownKind();
  const module = modules.find((m) => m.kind === kind);
  const rows = (games ?? []).filter((game) => game.kind === kind).flatMap(gameRow);
  document.getElementById("watchRows")?.replaceChildren(...rows);
  setText("watchGame", module ? posterTitle(module) : "");
  setText("watchCount", games && rows.length ? String(counts[kind] ?? 0) : "");
  setText("watchStatus", isOpen ? listStatus(rows.length, counts[kind] ?? 0) : "");
  setVisible("watchSearchBtn", !!games && !rows.length && ["lobby", "result"].includes(currentScreen(state)));
  const played = (k: string) => (counts[k] ? t("watch.count", { n: counts[k] }) : t("watch.nobody"));
  setGameNotes("watchKinds", (k) => (games ? played(k) : t("watch.loading")));
  document.querySelectorAll<HTMLElement>("#watchKinds .band").forEach((band) => {
    band.setAttribute("aria-current", String(band.dataset.kind === kind));
    const figure = band.querySelector("[data-figure]");
    figure?.setAttribute("aria-hidden", "true"); // the note says it in words
    if (figure) figure.textContent = games ? String(counts[band.dataset.kind ?? ""] ?? 0) : "";
  });
  const head = document.getElementById("watchHead");
  if (head) head.dataset.kind = kind;
  const columns = document.getElementById("watchColumns");
  columns?.classList.toggle("split--picked", picked !== null);
  if (columns) columns.dataset.status = !games ? "loading" : rows.length ? "ready" : "empty";
  setDialogOpen("watchDialog", isOpen);
}

function listStatus(shown: number, all: number): string {
  if (!games) return t("watch.loading");
  if (!shown) return t("watch.none");
  return all > shown ? t("watch.more", { shown, n: all }) : "";
}

export function watchGame(gameId: string): void {
  if (!sendMessage({ type: CLIENT_MESSAGE_TYPES.WATCH_GAME, game_id: gameId })) {
    showWarning(t("invite.offline"));
    return;
  }
  chosen = gameId;
  closeWatchList();
}

/** Call when the connection is restored. Returns false if no game is being watched. */
export function resumeWatching(): boolean {
  const { watching, finished, gameId } = state.gameState;
  if (!watching || finished || !gameId) return false;
  watchGame(gameId);
  return true;
}

export function handleWatchState(data: ServerTableState): void {
  if (!data.game_id || data.game_id !== chosen) return;
  const { watching, gameId } = state.gameState;
  if (gameId && !watching) return; // the player's own game has begun
  const before = gameId === data.game_id ? state.gameState : { ...emptyGameState(), watching: true };
  batch(() => {
    if (gameId !== data.game_id) dismissGameResult();
    setState({ gameState: applyGameState(before, data, Date.now()) });
    gameChanged();
  });
  reportNews(before, state.gameState, state.playerId);
  if (!data.finished) {
    startGameTimer();
    return;
  }
  chosen = "";
  stopGameTimer();
  showGameResult(data);
}

/** The server says that the game cannot be watched: it has ended, maybe while there was no connection. */
export function watchFailed(): void {
  if (!chosen) return;
  chosen = "";
  if (state.gameState.watching && !state.gameState.finished) leaveTable();
}

export function stopWatching(): void {
  sendMessage({ type: CLIENT_MESSAGE_TYPES.STOP_WATCHING });
  chosen = "";
  leaveTable();
  focusLobby(); // the pressed button has disappeared
}

function leaveTable(): void {
  stopGameTimer();
  batch(() => {
    setState({ gameState: emptyGameState() });
    gameChanged();
  });
}

/** What a player needs and a watcher does not, and the other way round. */
export function renderWatchControls(): void {
  const { watching, finished } = state.gameState;
  setVisible("stopWatchBtn", watching && !finished);
  setVisible("giveUpBtn", !watching);
  setVisible("otherGamesBtn", watching);
  setVisible("gameResultRating", !watching && !state.guest);
}
