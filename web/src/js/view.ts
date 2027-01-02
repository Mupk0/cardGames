// Shows the state on the page. It is called after every change of the state, so nobody has to ask for it, and
// every part may be repeated with the same state.

import { t } from "../i18n/i18n";
import { renderAuthPoster } from "./authPoster";
import { renderBotOffer } from "./bot";
import { setDialogOpen, setText, setVisible } from "./dom";
import { renderGameChoice } from "./gameChoice";
import { shownModule } from "./games";
import { closeGuestDialogs, renderGuest, shownName } from "./guest";
import { closeHistory } from "./history";
import { closeLeaderboard } from "./leaderboard";
import { showInvite, showSearching } from "./lobbyView";
import { closeMenu } from "./menus";
import { renderPlayerStats } from "./playerStats";
import { renderRematch } from "./rematch";
import { renderGame } from "./render";
import { type Place, withScreenMotion } from "./screenMotion";
import { currentScreen, type Screen, state } from "./state";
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
  const screen = currentScreen(state);
  withScreenMotion(placeOf(screen), state.chosenKind, () => showScreen(screen));
  syncConnection();
  closeOutdatedDialogs();
  if (state.gameState.open) renderGame(); // after the table has become visible, or its cards could not move
  updateTurnSignal();
  keepScreenOn(currentScreen(state) === "game");
}

function placeOf(screen: Screen): Place {
  if (screen === "lobby" || screen === "rejoin") return state.gamePage ? "page" : "list";
  return screen === "game" || screen === "result" ? "table" : screen;
}

function showScreen(screen: Screen): void {
  const playing = screen === "game" || screen === "result";
  setVisible("authSection", screen === "auth");
  document.body.classList.toggle("poster-auth", screen === "auth");
  renderAuthPoster();
  setVisible("otherTabSection", screen === "otherTab");
  setVisible("loadingSection", screen === "loading");
  showLoading(screen === "loading" && !state.entering);
  document.body.classList.toggle("poster-notice", screen === "loading" || screen === "otherTab");
  const choosing = screen === "lobby" || screen === "rejoin";
  const inLobby = choosing || screen === "searching" || screen === "inviting";
  setVisible("lobbySection", inLobby);
  document.body.classList.toggle("poster-lobby", inLobby);
  document.body.classList.toggle("poster-lobby--list", choosing && !state.gamePage);
  document.body.classList.toggle("poster-table", playing);
  setVisible("gameSection", playing);
  setVisible("activeGameNotice", screen === "rejoin");
  placePlayerMenu(playing);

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
  renderGameChoice(choosing, screen === "inviting");
  renderPlayerStats();
}

/** The page is loading, or the cards of a game are being dealt. */
function showLoading(dealing: boolean): void {
  setText("loadingText", t(dealing ? "lobby.gameStarts" : "game.loadingDefault"));
  const section = document.getElementById("loadingSection");
  section?.classList.toggle("loading-section--dealing", dealing);
  if (dealing && section) section.dataset.kind = shownModule().kind;
}

/** The table has one menu: what the player has in the lobby is there as well, before the button to give up. */
function placePlayerMenu(playing: boolean): void {
  const items = document.getElementById("playerMenuItems");
  const menu = document.querySelector(playing ? "#gameMenu .menu__items" : "#userInfo .menu__items");
  if (!items || !menu || items.parentElement === menu) return;
  closeMenu(); // or an open one would be empty
  menu.insertBefore(items, playing ? document.getElementById("giveUpBtn") : null);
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
