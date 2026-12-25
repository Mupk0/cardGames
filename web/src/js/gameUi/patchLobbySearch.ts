import type { LobbyPlayer } from "../../gameTypes";
import { t } from "../../i18n/i18n";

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
    // The server does not count a player who has just finished a game: "0 online" would be wrong
    searchStatusEl.textContent = totalPlayersCounter > 0 ? t("lobby.onlineTotal", { n: totalPlayersCounter }) : "";
  } else {
    searchStatusEl.textContent = t("lobby.searching", { n: readyPlayersCounter });
  }
}
