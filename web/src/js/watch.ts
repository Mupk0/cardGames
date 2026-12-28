// Watching the games of other players: a list to choose from, then the table without the cards in the hands.

import type { Incoming, ServerTableState } from "../gameTypes";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES, type GamesMessage, type ListedGame } from "../wsproto/messages.gen";
import { setDialogOpen, setText, setVisible } from "./dom";
import { applyGameState } from "./gameMessage";
import { gameChanged, modules } from "./games";
import { dismissGameResult, showGameResult } from "./gameUi/gameResult";
import { reportNews } from "./gameUi/moveNews";
import { showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { batch, emptyGameState, setState, state } from "./state";
import { formatGameTime, startGameTimer, stopGameTimer } from "./timers";

/** null while the server has not answered */
let games: ListedGame[] | null = null;
let isOpen = false;
/** The game that the player has chosen; messages about others are late */
let chosen = "";

export function openWatchList(): void {
  isOpen = true;
  refreshWatchList();
}

export function closeWatchList(): void {
  isOpen = false;
  games = null;
  renderWatchList();
}

export function refreshWatchList(): void {
  games = null;
  if (!sendMessage({ type: CLIENT_MESSAGE_TYPES.LIST_GAMES })) {
    isOpen = false;
    showWarning(t("invite.offline"));
  }
  renderWatchList();
}

export function handleGames(data: Incoming<GamesMessage>): void {
  if (!isOpen) return;
  games = data.games ?? [];
  renderWatchList();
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
  note.textContent = `${t(module.name)} · ${t(module.watchNote, { time: formatGameTime(game.elapsed_time), n: game.deck_size })}`;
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
  const rows = (games ?? []).flatMap(gameRow);
  document.getElementById("watchRows")?.replaceChildren(...rows);
  setText("watchStatus", !isOpen || rows.length ? "" : t(games ? "watch.none" : "watch.loading"));
  setDialogOpen("watchDialog", isOpen);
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
  document.getElementById("searchBtn")?.focus(); // the pressed button has disappeared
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
  setVisible("gameResultRating", !watching);
}
