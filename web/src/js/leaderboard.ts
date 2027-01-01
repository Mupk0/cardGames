// The best players of a game by rating: loaded from the server when the player opens the list.

import { t } from "../i18n/i18n";
import { getWithToken } from "./api";
import { setDialogOpen, setText } from "./dom";
import { figure } from "./cardArt";
import { posterTitle } from "./gameChoice";
import { modules, shownModule } from "./games";
import { state } from "./state";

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

const nameOf = (player: Leader) => (player.me ? t("leaderboard.you", { name: player.username }) : player.username);

/** The first three stand on a podium, as the king, the queen and the jack. */
function podiumStep(player: Leader, index: number): HTMLLIElement {
  const step = document.createElement("li");
  if (player.me) step.className = "podium__me";
  const art = document.createElement("div");
  art.className = "poster-art";
  art.setAttribute("aria-hidden", "true");
  art.innerHTML = figure((["K", "Q", "J"] as const)[index]); // our own, nothing from the server gets into it
  const block = document.createElement("div");
  block.className = "podium__step";
  const { place, rating, wins, losses } = player;
  const parts = { place, name: nameOf(player), rating, score: `${wins} / ${losses}`, record: t("auth.statRecord", { wins, losses }) };
  for (const [part, text] of Object.entries(parts)) {
    const line = document.createElement("span");
    line.className = part === "record" ? "visually-hidden" : `podium__${part}`;
    if (part === "score") line.setAttribute("aria-hidden", "true"); // the next one says it in words
    line.textContent = String(text);
    block.append(line);
  }
  step.append(art, block);
  return step;
}

function playerRow(player: Leader, index: number): HTMLTableRowElement {
  const row = document.createElement("tr");
  if (player.me) row.className = "leaderboard-me";
  if (hasGapBefore(players, index)) row.classList.add("leaderboard-gap");
  if (index < 3) row.classList.add("leaderboard-top"); // a phone has them only on the podium
  for (const text of [player.place, nameOf(player), player.rating, player.wins, player.losses]) {
    const cell = document.createElement("td");
    cell.textContent = String(text);
    row.append(cell);
  }
  return row;
}

/** Also called when the language changes. */
export function renderLeaderboard(): void {
  setDialogOpen("leaderboardSection", isOpen);
  const module = modules.find((m) => m.kind === kind);
  setText("leaderboardGame", module ? posterTitle(module) : "");
  const poster = document.getElementById("leaderboardPoster");
  if (poster) poster.dataset.kind = kind;
  const page = document.getElementById("leaderboardPage");
  if (page) page.dataset.status = status;
  document.getElementById("podium")?.replaceChildren(...players.slice(0, 3).map(podiumStep));
  document.getElementById("leaderboardBtn")?.setAttribute("aria-expanded", String(isOpen));
  document.getElementById("leaderboardTable")?.classList.toggle("hidden", players.length === 0);
  document.getElementById("leaderboardRows")?.replaceChildren(...players.map(playerRow));

  const messages: Record<Status, string> = {
    loading: t("leaderboard.loading"),
    failed: t("leaderboard.failed"),
    ready: players.some((p) => p.me) ? "" : t(state.guest ? "leaderboard.guest" : "leaderboard.notRanked"),
  };
  setText("leaderboardStatus", isOpen ? messages[status] : "");
  document.getElementById("leaderboardRetryBtn")?.classList.toggle("hidden", status !== "failed");
}
