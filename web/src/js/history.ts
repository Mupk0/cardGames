// The list of finished games: loaded from the server when the player opens it.

import { apiUrl } from "../env";
import { getLocale, hasMessage, t } from "../i18n/i18n";
import { setText } from "./dom";
import { ratingText } from "./gameUi/gameResult";
import { state } from "./state";

export interface HistoryGame {
  game_id: string;
  finished_at: string;
  outcome: "won" | "lost" | "draw";
  finish_reason?: string;
  opponent?: string;
  rating_before?: number;
  rating_after?: number;
}

interface HistoryPage {
  games: HistoryGame[];
  has_more: boolean;
}

type Status = "loading" | "ready" | "failed";

let games: HistoryGame[] = [];
let hasMore = false;
let status: Status = "ready";
let isOpen = false;
/** Changes with every request and on closing, so that a late response is ignored. */
let request = 0;

/** Texts of one row, in the current language. */
export function describeGame(game: HistoryGame): { outcome: string; details: string; rating: string; date: string } {
  const reasonKey = `history.reason.${game.finish_reason}`;
  const details = [t("history.opponent", { name: game.opponent || t("unknownPlayer") })];
  if (hasMessage(reasonKey)) details.push(t(reasonKey));
  return {
    outcome: t(`history.outcome.${game.outcome}`),
    details: details.join(" · "),
    rating: ratingText(game.rating_before ?? null, game.rating_after ?? null),
    date: new Date(game.finished_at).toLocaleString(getLocale(), { dateStyle: "medium", timeStyle: "short" }),
  };
}

async function fetchPage(before: string): Promise<HistoryPage> {
  const get = () =>
    fetch(apiUrl(`/api/games${before ? `?before=${encodeURIComponent(before)}` : ""}`), {
      headers: { Authorization: `Bearer ${state.authToken}` },
    });
  let response = await get();
  if (response.status === 401) {
    const { tryRefreshSession } = await import("./auth"); // auth.ts imports this module
    if (await tryRefreshSession()) response = await get();
  }
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return (await response.json()).data;
}

async function load(more: boolean): Promise<void> {
  const current = ++request;
  status = "loading";
  renderHistory();
  try {
    const page = await fetchPage(more ? (games.at(-1)?.game_id ?? "") : "");
    if (current !== request) return;
    games = more ? [...games, ...page.games] : page.games;
    hasMore = page.has_more;
    status = "ready";
  } catch (e) {
    if (current !== request) return;
    console.debug("Loading the game history failed: " + e);
    status = "failed";
  }
  renderHistory();
}

export function toggleHistory(): void {
  if (isOpen) {
    closeHistory();
    return;
  }
  isOpen = true;
  void load(false).then(() => document.getElementById("historySection")?.scrollIntoView({ block: "nearest" }));
}

/** Also forgets the loaded games: another player may sign in. */
export function closeHistory(): void {
  request++;
  isOpen = false;
  games = [];
  hasMore = false;
  status = "ready";
  renderHistory();
}

export function loadMoreHistory(): void {
  if (status !== "loading") void load(games.length > 0);
}

/** Adds a game that has just finished, if the list is open. */
export function refreshHistory(): void {
  if (isOpen) void load(false);
}

function gameRow(game: HistoryGame): HTMLLIElement {
  const row = document.createElement("li");
  row.className = `history-row history-row--${game.outcome}`;
  const texts = describeGame(game);
  for (const part of ["outcome", "details", "rating", "date"] as const) {
    const cell = document.createElement("span");
    cell.className = `history-row__${part}`;
    cell.textContent = texts[part];
    row.append(cell);
  }
  return row;
}

/** Also called when the language changes. */
export function renderHistory(): void {
  document.getElementById("historySection")?.classList.toggle("hidden", !isOpen);
  document.getElementById("historyBtn")?.setAttribute("aria-expanded", String(isOpen));
  document.getElementById("historyList")?.replaceChildren(...games.map(gameRow));

  const messages: Record<Status, string> = {
    loading: t("history.loading"),
    failed: t("history.failed"),
    ready: games.length === 0 ? t("history.empty") : "",
  };
  setText("historyStatus", isOpen ? messages[status] : "");
  const more = document.getElementById("historyMoreBtn");
  if (more) {
    more.classList.toggle("hidden", status !== "failed" && !hasMore);
    more.toggleAttribute("disabled", status === "loading");
    more.textContent = status === "failed" ? t("history.retry") : t("history.more");
  }
}
