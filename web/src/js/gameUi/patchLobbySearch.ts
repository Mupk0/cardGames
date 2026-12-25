import { t } from "../../i18n/i18n";

/** Shows how many players are in the lobby, or how many of them look for an opponent. */
export function patchLobbySearchStatus(online: number, searching: number): void {
  const searchStatusEl = document.getElementById("searchStatus");
  if (!searchStatusEl) return;

  if (searching > 0) {
    searchStatusEl.textContent = t("lobby.searching", { n: searching });
  } else {
    searchStatusEl.textContent = online > 0 ? t("lobby.onlineTotal", { n: online }) : "";
  }
}
