// Shows the state on the page. It is called after every change of the state, so nobody has to ask for it, and
// every part may be repeated with the same state.

import { t } from "../i18n/i18n";
import { renderBotOffer } from "./bot";
import { setDialogOpen, setText, setVisible } from "./dom";
import { renderGameChoice } from "./gameChoice";
import { chosenModule } from "./games";
import { closeGuestDialogs, renderGuest, shownName } from "./guest";
import { closeHistory } from "./history";
import { closeLeaderboard } from "./leaderboard";
import { showInvite, showSearching } from "./lobbyView";
import { renderPlayerStats } from "./playerStats";
import { renderRematch } from "./rematch";
import { renderGame } from "./render";
import { currentScreen, state } from "./state";
import { closeWatchList } from "./watch";
import { updateTurnSignal } from "./turnSignal";
import { showPlayer, showPlayerName, syncConnection } from "./ui";
import { keepScreenOn } from "./wakeLock";

let shownPlayerId: string | null = null;
let shownGameId: string | null = null;

export function renderView(): void {
  if (state.playerId !== shownPlayerId) {
    showPlayer(state.playerId, shownPlayerId !== null);
    shownPlayerId = state.playerId;
  }
  showPlayerName(shownName(state.username));
  showScreen();
  syncConnection();
  closeOutdatedDialogs();
  if (state.gameState.open) renderGame(); // after the table has become visible, or its cards could not move
  updateTurnSignal();
  keepScreenOn(currentScreen(state) === "game");
}

function showScreen(): void {
  const screen = currentScreen(state);
  const playing = screen === "game" || screen === "result";
  setVisible("authSection", screen === "auth");
  setVisible("otherTabSection", screen === "otherTab");
  setVisible("loadingSection", screen === "loading");
  setText("loadingText", t(state.entering ? "game.loadingDefault" : "lobby.gameStarts"));
  setVisible("lobbySection", screen !== "auth" && screen !== "otherTab" && screen !== "loading"); // during a game CSS hides it: it has nothing to offer
  setVisible("gameSection", playing);
  setVisible("activeGameNotice", screen === "rejoin");

  const searching = state.isSearchingForGame;
  const searchBtn = document.getElementById("searchBtn");
  if (searchBtn) {
    searchBtn.classList.toggle("search-btn--cancel", searching);
    searchBtn.classList.toggle("search-btn--default", !searching);
    searchBtn.classList.toggle("hidden", screen === "game" || screen === "rejoin" || screen === "inviting");
  }
  setVisible("playBotBtn", screen === "lobby");
  setVisible("inviteBtn", screen === "lobby");
  showInvite(screen === "inviting" ? state.invite : null);
  renderRematch(screen === "lobby" || screen === "searching");
  renderBotOffer();
  renderGuest();
  setVisible("inviteNotice", !!state.openedInvite);
  setText("searchBtn", t(searching ? "connection.cancelSearch" : "connection.searchGame"));
  showSearching(searching);
  renderGameChoice(screen === "lobby");
  renderPlayerStats();
  setText("searchStatus", lobbyText(state.lobby, chosenModule().kind));
}

/** How many players look for an opponent in this kind of game. */
export function lobbyText(lobby: { searching: Record<string, number> } | null, kind: string): string {
  const n = lobby?.searching[kind] ?? 0;
  return n > 0 ? t("lobby.searching", { n }) : "";
}

/** A dialog must not outlive the game it is about, nor cover a new one: its time is running. */
function closeOutdatedDialogs(): void {
  const { gameId } = state.gameState;
  if (gameId === shownGameId) return;
  shownGameId = gameId;
  setDialogOpen("giveUpDialog", false);
  setDialogOpen("rulesDialog", false);
  setDialogOpen("settingsDialog", false);
  closeGuestDialogs();
  if (gameId) {
    closeWatchList();
    closeHistory();
    closeLeaderboard();
  }
}
