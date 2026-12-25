/**
 * Vite entry: styles + DOM bindings (no global window handlers).
 * Scope: Vite + TypeScript in `web/`; React not used (see plan).
 */

import "./styles.css";
import "./game.css";

import { initI18n, setLocale, setLocaleChangeHandler, t, type LocaleCode } from "./i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "./wsConstants";
import { initDragAndDrop } from "./js/dragDrop";
import { initFormValidation, login, register, restoreSession, showLogin, showRegister, signOut } from "./js/auth";
import { setupGlobalErrorHandlers } from "./js/errorHandler";
import { endTurn, giveUp, pickUp } from "./js/game";
import { closeGameMenu, initGameMenu } from "./js/gameUi/gameMenu";
import { closeGiveUpDialog, openGiveUpDialog } from "./js/gameUi/giveUpDialog";
import { focusHand } from "./js/gameUi/cardKeyboard";
import { dismissGameResult, renderGameResult } from "./js/gameUi/gameResult";
import { resetSliceCache } from "./js/gameUi/sliceCache";
import { loadMoreHistory, renderHistory, toggleHistory } from "./js/history";
import { refreshLeaderboard, renderLeaderboard, toggleLeaderboard } from "./js/leaderboard";
import { playAgain, rejoinGame, syncSearchButtonI18n, toggleSearch } from "./js/lobby";
import { renderGame, renderOpponentsHands } from "./js/render";
import { state } from "./js/state";
import { initTurnSignal, toggleTurnSound, updateTurnSignal } from "./js/turnSignal";
import { refreshChromeI18n, toggleGameInfo, updateAuthUI } from "./js/ui";
import { initUIStateObservers } from "./js/uiStateObservers";
import { connectWebSocket, sendMessage } from "./js/websocket";

initI18n();

setLocaleChangeHandler(() => {
  refreshChromeI18n();
  syncSearchButtonI18n();
  renderHistory();
  renderLeaderboard();
  updateTurnSignal();
  if (state.gameState.gameId || state.gameState.finished) {
    resetSliceCache(); // the state is the same, but the texts are not
    renderGame();
    renderOpponentsHands();
    renderGameResult();
  }
});

document.getElementById("localeSelect")?.addEventListener("change", (ev) => {
  const v = (ev.target as HTMLSelectElement).value;
  if (v === "en" || v === "ru") {
    setLocale(v as LocaleCode);
  }
});

function bindClick(id: string, handler: () => void): void {
  document.getElementById(id)?.addEventListener("click", () => {
    handler();
  });
}

bindClick("loginBtn", () => {
  void login();
});
bindClick("openRegisterBtn", () => {
  showRegister();
});
bindClick("registerBtn", () => {
  void register();
});
bindClick("backToLoginBtn", () => {
  showLogin();
});
bindClick("logoutBtn", () => {
  signOut();
});
bindClick("historyBtn", () => {
  toggleHistory();
});
bindClick("leaderboardBtn", () => {
  toggleLeaderboard();
});
bindClick("leaderboardRetryBtn", () => {
  refreshLeaderboard();
});
bindClick("historyMoreBtn", () => {
  loadMoreHistory();
});
bindClick("rejoinGameBtn", () => {
  void rejoinGame();
});
bindClick("searchBtn", () => {
  void toggleSearch();
});
bindClick("toggleGameInfoBtn", () => {
  toggleGameInfo();
  closeGameMenu();
});
bindClick("turnSoundBtn", () => {
  toggleTurnSound();
});
bindClick("giveUpBtn", () => {
  closeGameMenu(); // first, so that the dialog returns the focus to the menu button
  openGiveUpDialog();
});
bindClick("giveUpCancelBtn", () => {
  closeGiveUpDialog();
});
bindClick("giveUpConfirmBtn", () => {
  closeGiveUpDialog();
  void giveUp();
});
bindClick("endTurnBtn", () => {
  void endTurn();
  focusHand(); // the button is about to disappear
});
bindClick("pickUpBtn", () => {
  void pickUp();
  focusHand();
});
bindClick("playAgainBtn", () => {
  playAgain();
});
bindClick("closeResultBtn", () => {
  dismissGameResult();
  document.getElementById("searchBtn")?.focus();
});

document.getElementById("loginUsername")?.addEventListener("keypress", (e) => {
  if (e.key === "Enter") void login();
});
document.getElementById("loginPassword")?.addEventListener("keypress", (e) => {
  if (e.key === "Enter") void login();
});
document.getElementById("regUsername")?.addEventListener("keypress", (e) => {
  if (e.key === "Enter") void register();
});
document.getElementById("regPassword")?.addEventListener("keypress", (e) => {
  if (e.key === "Enter") void register();
});

window.addEventListener("load", () => {
  setupGlobalErrorHandlers();
  initTurnSignal();
  initGameMenu();
  initUIStateObservers();
  initFormValidation();
  initDragAndDrop();
  updateAuthUI(!!state.playerId);
  restoreSession();
});

document.addEventListener("visibilitychange", async () => {
  if (!document.hidden && state.playerId && state.socket) {
    if (state.socket.readyState === WebSocket.CLOSED || state.socket.readyState === WebSocket.CLOSING) {
      const { log } = await import("./js/utils");
      log(t("journal.reconnecting"));
      if (state.gameState.gameId) {
        void connectWebSocket();
      }
    } else if (state.socket.readyState === WebSocket.OPEN && state.gameState.gameId) {
      const gid = state.gameState.gameId;
      sendMessage({ type: CLIENT_MESSAGE_TYPES.GET_GAME_STATE, game_id: gid });
    }
  }
});
