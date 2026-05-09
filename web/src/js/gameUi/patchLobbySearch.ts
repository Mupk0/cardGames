import type { LobbyPlayer } from "../../gameTypes";

/**
 * Patch the pre-game lobby search status line from a lobby player list slice.
 */
export function patchLobbySearchStatusFromPlayers(players: LobbyPlayer[]): void {
  const searchStatusEl = document.getElementById("searchStatus");
  if (!searchStatusEl) return;

  const totalPlayersCounter = players.length;
  const readyPlayers = players.filter((p) => p.ready);
  const readyPlayersCounter = readyPlayers.length;

  if (readyPlayersCounter === 0) {
    searchStatusEl.textContent = `${totalPlayersCounter} total online`;
  } else {
    searchStatusEl.textContent = `🔍 ${readyPlayersCounter} searching for game`;
  }
}
