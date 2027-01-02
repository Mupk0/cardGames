/**
 * Vite entry: styles + DOM bindings (no global window handlers).
 * Scope: Vite + TypeScript in `web/`; React not used (see plan).
 */

import "./fonts.css";
import "./styles.css";
import "./game.css";
import "./lobby.css";
import "./auth.css";
import "./table.css";
import "./result.css";
import "./games.css";
import "./pages.css";

import { initI18n, setLocale, setLocaleChangeHandler, type LocaleCode } from "./i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "./wsproto/messages.gen";
import { initDragAndDrop } from "./js/dragDrop";
import {
  chooseAuthForm,
  initFormValidation,
  leaveGuestForLogin,
  login,
  playAsGuest,
  register,
  readResetLink,
  requestPasswordReset,
  resetPassword,
  restoreSession,
  signOut,
  upgradeGuest,
} from "./js/auth";
import { bindDialog, focusLobby, setDialogOpen } from "./js/dom";
import { setupGlobalErrorHandlers } from "./js/errorHandler";
import { acceptBot, declineBot, playBot } from "./js/bot";
import { giveUp } from "./js/game";
import { closeGamePage, initGameChoice, makeGameCards } from "./js/gameChoice";
import { currentModule } from "./js/games";
import { endCardMotion } from "./js/gameUi/cardMotion";
import { openRules } from "./js/gameUi/gameParts";
import { renderGameResult } from "./js/gameUi/gameResult";
import { resetSliceCache } from "./js/gameUi/sliceCache";
import { cancelInvite, copyInvite, createInvite, readInviteLink, shareInvite } from "./js/invite";
import { initInstall, install, registerServiceWorker } from "./js/install";
import { closeHistory, fillHistory, loadMoreHistory, openHistory, renderHistory, showGameList } from "./js/history";
import { closeLeaderboard, refreshLeaderboard, renderLeaderboard, toggleLeaderboard } from "./js/leaderboard";
import { playAgain, rejoinGame, searchFromHistory, searchFromWatchList, stopSearch, toggleSearch } from "./js/lobby";
import { renderLobbyCards } from "./js/lobbyView";
import { closeMenu, initMenus } from "./js/menus";
import { drawFixedPictures } from "./js/posterArt";
import { handleMessage } from "./js/messages";
import { initCardHints, toggleCardHints } from "./js/cardHints";
import { initEffects, toggleEffects } from "./js/effectsSetting";
import { initPosterTilt } from "./js/posterTilt";
import { initTableColor } from "./js/tableColor";
import { initAccessibility, toggleFourColors, toggleSpeech } from "./js/accessibility";
import { closeResult, offerRematch } from "./js/rematch";
import { sendMessage } from "./js/socket";
import { state, subscribe } from "./js/state";
import { initGameNotice, toggleGameNotice } from "./js/gameNotice";
import { initSound, toggleCardSounds, toggleTurnSound, toggleVibration } from "./js/sound";
import { initTurnSignal } from "./js/turnSignal";
import { clearAuthForms, initGameInfo, refreshGameInfoI18n, revealPassword, toggleGameInfo } from "./js/ui";
import { closeWatchList, initWatchList, openWatchList, refreshWatchList, renderWatchList, showWatchKinds, stopWatching } from "./js/watch";
import { renderView } from "./js/view";
import { initWakeLock } from "./js/wakeLock";
import { playInThisTab, reconnectAfterOffline, reconnectNow, setConnectionHandlers } from "./js/websocket";

// The journal is for debugging: players see notifications instead. Without the panel log() does nothing.
if (import.meta.env.PROD) document.getElementById("logSection")?.remove();

initI18n();
initInstall();

setLocaleChangeHandler(() => {
  refreshGameInfoI18n();
  renderLobbyCards();
  makeGameCards();
  renderHistory();
  renderLeaderboard();
  renderWatchList();
  renderGameResult();
  resetSliceCache(); // the state is the same, but the texts are not
  renderView();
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
bindClick("guestBtn", () => {
  void playAsGuest();
});
bindClick("startLoginBtn", () => {
  chooseAuthForm("login");
  document.getElementById("loginUsername")?.focus();
});
bindClick("startRegisterBtn", () => {
  chooseAuthForm("register");
  document.getElementById("regUsername")?.focus();
});
bindClick("authBackBtn", () => {
  const { form } = document.getElementById("authSection")?.dataset ?? {};
  const back = form === "login" || form === "register" ? "start" : "login";
  chooseAuthForm(back);
  document.getElementById(back === "start" ? "guestBtn" : "loginUsername")?.focus(); // the pressed button may have disappeared
});
bindClick("forgotDoneBtn", () => {
  chooseAuthForm("login");
  document.getElementById("loginUsername")?.focus();
});
for (const id of ["menuUpgradeBtn", "bannerUpgradeBtn", "resultUpgradeBtn"]) {
  bindClick(id, () => {
    closeMenu(); // first, so that the dialog returns the focus to the menu button
    setDialogOpen("upgradeDialog", true);
  });
}
bindClick("upgradeBtn", () => {
  void upgradeGuest();
});
bindClick("upgradeCloseBtn", () => {
  setDialogOpen("upgradeDialog", false);
});
for (const id of ["menuLoginBtn", "upgradeLoginBtn"]) {
  bindClick(id, () => {
    closeMenu();
    setDialogOpen("upgradeDialog", false);
    setDialogOpen("leaveGuestDialog", true);
  });
}
bindClick("leaveGuestCancelBtn", () => {
  setDialogOpen("leaveGuestDialog", false);
});
bindClick("leaveGuestBtn", () => {
  setDialogOpen("leaveGuestDialog", false);
  leaveGuestForLogin();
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
bindClick("openForgotBtn", () => {
  chooseAuthForm("forgot");
  document.getElementById("forgotEmail")?.focus();
});
bindClick("forgotBtn", () => {
  void requestPasswordReset();
});
bindClick("resetBtn", () => {
  void resetPassword();
});
bindClick("logoutBtn", () => {
  closeMenu();
  signOut();
});
bindClick("historyBtn", () => {
  closeMenu();
  openHistory();
});
bindClick("leaderboardBtn", toggleLeaderboard);
bindClick("cardHintsBtn", toggleCardHints);
bindClick("effectsBtn", toggleEffects);
bindClick("speechBtn", toggleSpeech);
bindClick("fourColorsBtn", toggleFourColors);
bindClick("settingsBtn", () => {
  closeMenu(); // first, so that the dialog returns the focus to the menu button
  setDialogOpen("settingsDialog", true);
});
bindClick("settingsCloseBtn", () => {
  setDialogOpen("settingsDialog", false);
});
bindClick("installBtn", () => {
  setDialogOpen("settingsDialog", false);
  install();
});
bindClick("historyBackBtn", showGameList);
bindClick("historyCloseBtn", () => {
  closeHistory();
});
bindClick("leaderboardCloseBtn", () => {
  closeLeaderboard();
});
bindClick("leaderboardRetryBtn", () => {
  refreshLeaderboard();
});
bindClick("historySearchBtn", searchFromHistory);
bindClick("historyMoreBtn", () => {
  loadMoreHistory();
});
bindClick("rejoinGameBtn", () => {
  void rejoinGame();
});
bindClick("searchBtn", () => {
  void toggleSearch();
});
bindClick("playBotBtn", playBot);
bindClick("acceptBotBtn", acceptBot);
bindClick("declineBotBtn", declineBot);
bindClick("rematchBtn", offerRematch);
bindClick("acceptRematchBtn", offerRematch);
bindClick("inviteBtn", createInvite);
bindClick("closeGamePageBtn", closeGamePage);
bindClick("watchBtn", () => {
  closeMenu();
  openWatchList();
});
bindClick("watchKindBtn", () => openWatchList(state.chosenKind));
bindClick("watchCloseBtn", closeWatchList);
bindClick("watchBackBtn", showWatchKinds);
bindClick("watchSearchBtn", searchFromWatchList);
bindClick("watchRefreshBtn", refreshWatchList);
bindClick("stopWatchBtn", stopWatching);
bindClick("cancelInviteBtn", cancelInvite);
bindClick("copyInviteBtn", () => {
  void copyInvite();
});
bindClick("shareInviteBtn", () => {
  void shareInvite();
});
bindClick("toggleGameInfoBtn", () => {
  toggleGameInfo();
  closeMenu();
});
bindClick("rulesBtn", openRules);
bindClick("gameRulesBtn", () => {
  closeMenu(); // first, so that the dialog returns the focus to the menu button
  openRules();
});
bindClick("rulesCloseBtn", () => {
  setDialogOpen("rulesDialog", false);
});
bindClick("reconnectBtn", () => {
  reconnectNow();
});
bindClick("playHereBtn", playInThisTab);
bindClick("turnSoundBtn", toggleTurnSound);
bindClick("cardSoundsBtn", toggleCardSounds);
bindClick("vibrationBtn", toggleVibration);
bindClick("gameNoticeBtn", () => {
  void toggleGameNotice();
});
bindClick("giveUpBtn", () => {
  closeMenu(); // first, so that the dialog returns the focus to the menu button
  setDialogOpen("giveUpDialog", true);
});
bindClick("giveUpCancelBtn", () => {
  setDialogOpen("giveUpDialog", false);
});
bindClick("giveUpConfirmBtn", () => {
  setDialogOpen("giveUpDialog", false);
  void giveUp();
});
bindClick("playAgainBtn", () => {
  playAgain();
});
bindClick("otherGamesBtn", () => {
  const { kind } = currentModule();
  closeResult();
  openWatchList(kind);
});
bindClick("closeResultBtn", () => {
  closeResult();
  focusLobby();
});

for (const [submit, ids] of [
  [login, ["loginUsername", "loginPassword"]],
  [register, ["regUsername", "regEmail", "regPassword"]],
  [requestPasswordReset, ["forgotEmail"]],
  [resetPassword, ["newPassword"]],
  [upgradeGuest, ["upgradeUsername", "upgradeEmail", "upgradePassword"]],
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
  if (import.meta.env.PROD) registerServiceWorker();
  setupGlobalErrorHandlers();
  initSound();
  initTurnSignal();
  initGameNotice();
  initWakeLock();
  initAccessibility();
  initCardHints();
  initEffects();
  initTableColor();
  initMenus();
  initGameInfo();
  initGameChoice();
  initPosterTilt();
  initWatchList();
  renderLobbyCards();
  drawFixedPictures();
  bindDialog("historySection", closeHistory);
  bindDialog("leaderboardSection", closeLeaderboard);
  bindDialog("watchDialog", closeWatchList);
  bindDialog("rulesDialog", () => {});
  bindDialog("settingsDialog", () => {});
  bindDialog("upgradeDialog", clearAuthForms); // the next person at this computer must not find the password
  bindDialog("leaveGuestDialog", () => {});
  bindDialog("giveUpDialog", () => {});
  setConnectionHandlers({
    onMessage: handleMessage,
    onReconnectFailed: () => {
      if (state.isSearchingForGame) stopSearch();
    },
  });
  subscribe(renderView);
  renderView();
  delete document.documentElement.dataset.entering; // see public/entering.js
  initFormValidation();
  initDragAndDrop(() => currentModule().dropRules);
  readInviteLink();
  if (readResetLink()) {
    chooseAuthForm("reset"); // not the game of whoever is signed in here
    return;
  }
  restoreSession();
});



// A link from a letter put into the address of an open page does not load it again
window.addEventListener("hashchange", () => {
  if (readResetLink()) location.reload();
});

window.addEventListener("resize", endCardMotion);
window.addEventListener("resize", fillHistory);

// Safari keeps the styles of the old size, e.g. after a phone is turned, because of the container with the cards
window.addEventListener("resize", () => {
  const board = document.querySelector<HTMLElement>(".board");
  if (!board) return;
  const focused = document.activeElement;
  board.style.display = "none";
  void board.offsetHeight;
  board.style.display = "";
  if (focused instanceof HTMLElement && board.contains(focused)) focused.focus({ preventScroll: true });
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
