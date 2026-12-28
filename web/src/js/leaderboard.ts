// The best players of each game by rating: loaded from the server when the player opens the list.

import { t } from "../i18n/i18n";
import { getWithToken } from "./api";
import { setDialogOpen, setText } from "./dom";
import { gameButtons, markGameButton } from "./gameChoice";
import { shownModule } from "./games";
import { initials } from "./timers";

export interface Leader {
  place: number;
  username: string;
  rating: number;
  wins: number;
  losses: number;
  me?: boolean;
}

type Status = "loading" | "ready" | "failed";

let players: Leader[] = [];
let status: Status = "ready";
let isOpen = false;
let kind = "";
/** Changes with every request and on closing, so that a late response is ignored. */
let request = 0;

/** Whether there are players between this row and the previous one: the player's own row may be far below. */
export function hasGapBefore(list: Leader[], index: number): boolean {
  const previous = list[index - 1];
  // Players with the same rating share a place, so the next place may be greater by more than one
  return !!previous && !!list[index].me && list[index].place > index + 1;
}

async function load(): Promise<void> {
  const current = ++request;
  status = "loading";
  renderLeaderboard();
  try {
    const data = await getWithToken<{ players: Leader[] }>(`/api/leaderboard?kind=${encodeURIComponent(kind)}`);
    if (current !== request) return;
    players = data.players;
    status = "ready";
  } catch (e) {
    if (current !== request) return;
    console.debug("Loading the leaderboard failed: " + e);
    status = "failed";
  }
  renderLeaderboard();
}

export function toggleLeaderboard(): void {
  if (isOpen) {
    closeLeaderboard();
    return;
  }
  isOpen = true;
  kind = shownModule().kind;
  void load();
}

function showGame(chosen: string): void {
  if (chosen === kind) return;
  kind = chosen;
  players = []; // these are of the other game
  void load();
}

export function initLeaderboard(): void {
  document.getElementById("leaderboardGames")?.replaceChildren(...gameButtons(showGame));
}

export function closeLeaderboard(): void {
  request++;
  isOpen = false;
  players = [];
  status = "ready";
  renderLeaderboard();
}

/** Shows the ratings after a finished game, if the list is open. Also used to try again after an error. */
export function refreshLeaderboard(): void {
  if (isOpen) void load();
}

function playerRow(player: Leader, index: number): HTMLTableRowElement {
  const row = document.createElement("tr");
  if (player.me) row.className = "leaderboard-me";
  if (hasGapBefore(players, index)) row.classList.add("leaderboard-gap");
  if (player.place <= 3) row.classList.add(`leaderboard-top${player.place}`);
  const name = player.me ? t("leaderboard.you", { name: player.username }) : player.username;
  for (const text of [player.place, name, player.rating, player.wins, player.losses]) {
    const cell = document.createElement("td");
    cell.textContent = String(text);
    if (text === name) cell.dataset.initials = initials(player.username);
    row.append(cell);
  }
  return row;
}

/** Also called when the language changes. */
export function renderLeaderboard(): void {
  setDialogOpen("leaderboardSection", isOpen);
  markGameButton("leaderboardGames", kind);
  document.getElementById("leaderboardBtn")?.setAttribute("aria-expanded", String(isOpen));
  document.getElementById("leaderboardTable")?.classList.toggle("hidden", players.length === 0);
  document.getElementById("leaderboardRows")?.replaceChildren(...players.map(playerRow));

  const messages: Record<Status, string> = {
    loading: t("leaderboard.loading"),
    failed: t("leaderboard.failed"),
    ready: players.some((p) => p.me) ? "" : t("leaderboard.notRanked"),
  };
  setText("leaderboardStatus", isOpen ? messages[status] : "");
  document.getElementById("leaderboardRetryBtn")?.classList.toggle("hidden", status !== "failed");
}
