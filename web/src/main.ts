/**
 * Vite entry: styles + DOM bindings (no global window handlers).
 * Scope: Vite + TypeScript in `web/`; React not used (see plan).
 */

import "./styles.css";
import "./game.css";

import { initI18n, setLocale, setLocaleChangeHandler, type LocaleCode } from "./i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "./wsConstants";
import { initDragAndDrop } from "./js/dragDrop";
import { chooseAuthForm, initFormValidation, login, register, restoreSession, signOut } from "./js/auth";
import { bindDialog, setDialogOpen } from "./js/dom";
import { setupGlobalErrorHandlers } from "./js/errorHandler";
import { endTurn, giveUp, pickUp } from "./js/game";
import { closeGiveUpDialog, openGiveUpDialog } from "./js/gameUi/giveUpDialog";
import { focusHand } from "./js/gameUi/cardKeyboard";
import { dismissGameResult, renderGameResult } from "./js/gameUi/gameResult";
import { resetSliceCache } from "./js/gameUi/sliceCache";
import { closeHistory, loadMoreHistory, renderHistory, toggleHistory } from "./js/history";
import { closeLeaderboard, refreshLeaderboard, renderLeaderboard, toggleLeaderboard } from "./js/leaderboard";
import { playAgain, rejoinGame, syncSearchButtonI18n, toggleSearch } from "./js/lobby";
import { dealAuthFan, renderLobbyCards } from "./js/lobbyView";
import { closeMenu, initMenus } from "./js/menus";
import { renderGame, renderOpponentsHands } from "./js/render";
import { state } from "./js/state";
import { initTurnSignal, toggleTurnSound, updateTurnSignal } from "./js/turnSignal";
import { refreshChromeI18n, revealPassword, toggleGameInfo, updateAuthUI } from "./js/ui";
import { initUIStateObservers } from "./js/uiStateObservers";
import { reconnectAfterOffline, reconnectNow, sendMessage } from "./js/websocket";

// The journal is for debugging: players see notifications instead. Without the panel log() does nothing.
if (import.meta.env.PROD) document.getElementById("logSection")?.remove();

initI18n();

setLocaleChangeHandler(() => {
  refreshChromeI18n();
  syncSearchButtonI18n();
  renderLobbyCards();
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

document.querySelectorAll<HTMLElement>("[data-locale]").forEach((button) => {
  button.addEventListener("click", () => setLocale(button.dataset.locale as LocaleCode));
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
  chooseAuthForm("register");
});
bindClick("registerBtn", () => {
  void register();
});
bindClick("openLoginBtn", () => {
  chooseAuthForm("login");
});
bindClick("logoutBtn", () => {
  closeMenu("userInfo");
  signOut();
});
bindClick("historyBtn", () => {
  closeMenu("userInfo");
  toggleHistory();
});
bindClick("leaderboardBtn", () => {
  closeMenu("userInfo");
  toggleLeaderboard();
});
bindClick("historyCloseBtn", () => {
  closeHistory();
});
bindClick("leaderboardCloseBtn", () => {
  closeLeaderboard();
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
  closeMenu("gameMenu");
});
for (const id of ["lobbyRulesBtn", "gameRulesBtn"]) {
  bindClick(id, () => {
    closeMenu("gameMenu"); // first, so that the dialog returns the focus to the menu button
    setDialogOpen("rulesDialog", true);
  });
}
for (const id of ["rulesCloseBtn", "rulesDoneBtn"]) {
  bindClick(id, () => {
    setDialogOpen("rulesDialog", false);
  });
}
bindClick("reconnectBtn", () => {
  reconnectNow();
});
bindClick("turnSoundBtn", () => {
  toggleTurnSound();
});
bindClick("giveUpBtn", () => {
  closeMenu("gameMenu"); // first, so that the dialog returns the focus to the menu button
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

for (const [submit, ids] of [
  [login, ["loginUsername", "loginPassword"]],
  [register, ["regUsername", "regPassword"]],
] as const) {
  for (const id of ids) {
    document.getElementById(id)?.addEventListener("keypress", (e) => {
      if (e.key === "Enter") void submit();
    });
  }
}
document.querySelectorAll<HTMLElement>("[data-reveals]").forEach((button) => {
  button.addEventListener("click", () => revealPassword(button, button.getAttribute("aria-pressed") !== "true"));
});

window.addEventListener("load", () => {
  setupGlobalErrorHandlers();
  initTurnSignal();
  initMenus();
  renderLobbyCards();
  dealAuthFan();
  bindDialog("historySection", closeHistory);
  bindDialog("leaderboardSection", closeLeaderboard);
  bindDialog("rulesDialog", () => {});
  initUIStateObservers();
  initFormValidation();
  initDragAndDrop();
  updateAuthUI(!!state.playerId);
  restoreSession();
});

window.addEventListener("online", reconnectAfterOffline);

// Phones close the connection of a page in the background
document.addEventListener("visibilitychange", () => {
  if (document.hidden) return;
  if (state.socket?.readyState === WebSocket.OPEN) {
    const gameId = state.gameState.gameId;
    if (gameId) sendMessage({ type: CLIENT_MESSAGE_TYPES.GET_GAME_STATE, game_id: gameId });
  } else {
    reconnectNow();
  }
});
