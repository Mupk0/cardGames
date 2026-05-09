/**
 * Vite entry: styles + DOM bindings (no global window handlers).
 * Scope: Vite + TypeScript in `web/`; React not used (see plan).
 */

import "./styles.css";

import { CLIENT_MESSAGE_TYPES } from "./wsConstants";
import { initDragAndDrop } from "./js/dragDrop";
import { initFormValidation, login, logout, register, restoreSession, showLogin, showRegister } from "./js/auth";
import { setupGlobalErrorHandlers } from "./js/errorHandler";
import { endTurn, giveUp, pickUp } from "./js/game";
import { rejoinGame, toggleSearch } from "./js/lobby";
import { state } from "./js/state";
import { toggleGameInfo, updateAuthUI } from "./js/ui";
import { initUIStateObservers } from "./js/uiStateObservers";
import { connectWebSocket, sendMessage } from "./js/websocket";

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
  void logout();
});
bindClick("rejoinGameBtn", () => {
  void rejoinGame();
});
bindClick("searchBtn", () => {
  void toggleSearch();
});
bindClick("toggleGameInfoBtn", () => {
  toggleGameInfo();
});
bindClick("giveUpBtn", () => {
  void giveUp();
});
bindClick("endTurnBtn", () => {
  void endTurn();
});
bindClick("pickUpBtn", () => {
  void pickUp();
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
  initUIStateObservers();
  initFormValidation();
  initDragAndDrop();
  updateAuthUI(!!state.authToken);
  void restoreSession();
});

document.addEventListener("visibilitychange", async () => {
  if (!document.hidden && state.authToken && state.socket) {
    if (state.socket.readyState === WebSocket.CLOSED || state.socket.readyState === WebSocket.CLOSING) {
      const { log } = await import("./js/utils");
      log("🔄 Connection lost, attempting to reconnect...");
      if (state.gameState.gameId) {
        connectWebSocket();
      }
    } else if (state.socket.readyState === WebSocket.OPEN && state.gameState.gameId) {
      const gid = state.gameState.gameId;
      sendMessage({ type: CLIENT_MESSAGE_TYPES.GET_GAME_STATE, game_id: gid });
    }
  }
});
