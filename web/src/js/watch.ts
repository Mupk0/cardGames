// Watching the games of other players: the kinds of games, the list of one kind, then the table without the cards in the
// hands. On a wide window the kinds and the list are next to each other.

import type { Incoming, ServerTableState } from "../gameTypes";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES, type GamesMessage, type ListedGame } from "../wsproto/messages.gen";
import { focusLobby, setDialogOpen, setText, setVisible } from "./dom";
import { applyGameState } from "./gameMessage";
import { gameCard, openGame, setGameNotes } from "./gameChoice";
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

/** The same width as in styles.css */
const isWide = () => window.matchMedia("(min-width: 800px)").matches;

/** `kind`: open the list of this game at once. */
export function openWatchList(kind?: string): void {
  isOpen = true;
  makeKindCards();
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

/** The cards are made every time: the letters on them depend on the language. */
function makeKindCards(): void {
  const cards = modules.map((module) =>
    gameCard(module, () => {
      pickKind(module.kind);
      renderWatchList();
      if (!isWide()) document.getElementById("watchGame")?.focus(); // the pressed button has disappeared
    }),
  );
  document.getElementById("watchKinds")?.replaceChildren(...cards);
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

function gameRow(game: ListedGame): HTMLLIElement[] {
  const module = modules.find((m) => m.kind === game.kind);
  if (!module) return []; // the server is newer than this page
  const row = document.createElement("li");
  row.className = "watch-row";
  const text = document.createElement("div");
  text.className = "watch-row__text";
  const names = document.createElement("strong");
  names.textContent = game.players.map((p) => `${p.username} (${p.rating})`).join(" — ");
  const note = document.createElement("span");
  note.className = "watch-row__note";
  note.textContent = t(module.watchNote, { time: formatGameTime(game.elapsed_time), n: game.deck_size });
  text.append(names, note);
  const button = document.createElement("button");
  button.type = "button";
  button.className = "btn btn--primary";
  button.textContent = t("watch.start");
  button.setAttribute("aria-label", `${t("watch.start")}: ${names.textContent}`);
  button.addEventListener("click", () => watchGame(game.game_id));
  row.append(text, button);
  return [row];
}

/** Also called when the language changes. */
export function renderWatchList(): void {
  const kind = shownKind();
  const rows = (games ?? []).filter((game) => game.kind === kind).flatMap(gameRow);
  document.getElementById("watchRows")?.replaceChildren(...rows);
  setText("watchGame", t(modules.find((m) => m.kind === kind)?.name ?? ""));
  setText("watchStatus", isOpen ? listStatus(rows.length, counts[kind] ?? 0) : "");
  setVisible("watchSearchBtn", !!games && !rows.length && ["lobby", "result"].includes(currentScreen(state)));
  setGameNotes("watchKinds", (k) => (games ? t("watch.count", { n: counts[k] ?? 0 }) : t("watch.loading")));
  document.querySelectorAll<HTMLElement>("#watchKinds .game-card").forEach((card) => {
    card.setAttribute("aria-current", String(card.dataset.kind === kind));
  });
  document.getElementById("watchColumns")?.classList.toggle("watch--picked", picked !== null);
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
