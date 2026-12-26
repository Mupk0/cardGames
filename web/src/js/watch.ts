// Watching the games of other players: a list to choose from, then the table without the cards in the hands.

import type { ServerGameStatePayload } from "../gameTypes";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsConstants";
import { setDialogOpen, setText, setVisible } from "./dom";
import { applyGameState } from "./gameMessage";
import { hideBeatenCards, timeBeatenCards } from "./gameUi/beatenCards";
import { dismissGameResult, showGameResult } from "./gameUi/gameResult";
import { reportNews } from "./gameUi/moveNews";
import { showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { batch, emptyGameState, setState, state } from "./state";
import { formatGameTime, startGameTimer, stopGameTimer } from "./timers";

export interface ListedGame {
  game_id: string;
  players: { username: string; rating: number }[];
  deck_size: number;
  elapsed_time: number;
}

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

export function handleGames(data: { games?: ListedGame[] }): void {
  if (!isOpen) return;
  games = data.games ?? [];
  renderWatchList();
}

function gameRow(game: ListedGame): HTMLLIElement {
  const row = document.createElement("li");
  row.className = "watch-row";
  const text = document.createElement("div");
  text.className = "watch-row__text";
  const names = document.createElement("strong");
  names.textContent = game.players.map((p) => `${p.username} (${p.rating})`).join(" — ");
  const note = document.createElement("span");
  note.className = "watch-row__note";
  note.textContent = t("watch.about", { time: formatGameTime(game.elapsed_time), n: game.deck_size });
  text.append(names, note);
  const button = document.createElement("button");
  button.type = "button";
  button.className = "btn btn--primary";
  button.textContent = t("watch.start");
  button.setAttribute("aria-label", `${t("watch.start")}: ${names.textContent}`);
  button.addEventListener("click", () => watchGame(game.game_id));
  row.append(text, button);
  return row;
}

/** Also called when the language changes. */
export function renderWatchList(): void {
  document.getElementById("watchRows")?.replaceChildren(...(games ?? []).map(gameRow));
  setText("watchStatus", !isOpen || games?.length ? "" : t(games ? "watch.none" : "watch.loading"));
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

export function handleWatchState(data: ServerGameStatePayload): void {
  if (!data.game_id || data.game_id !== chosen) return;
  const { watching, gameId } = state.gameState;
  if (gameId && !watching) return; // the player's own game has begun
  const before = gameId === data.game_id ? state.gameState : { ...emptyGameState(), watching: true };
  batch(() => {
    if (gameId !== data.game_id) {
      dismissGameResult();
      hideBeatenCards();
    }
    setState({ gameState: applyGameState(before, data, Date.now()) });
    timeBeatenCards();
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
    hideBeatenCards();
    setState({ gameState: emptyGameState() });
  });
}

/** What a player needs and a watcher does not, and the other way round. */
export function renderWatchControls(): void {
  const { watching, finished } = state.gameState;
  setVisible("stopWatchBtn", watching && !finished);
  setVisible("giveUpBtn", !watching);
  setVisible("gameResultRating", !watching);
}
