// The games of the player: the list with their ratings, see ./playerStats, and the finished games of the chosen one,
// which are loaded from the server when the player opens it.

import { getLocale, hasMessage, t } from "../i18n/i18n";
import { getWithToken } from "./api";
import { openGame, posterTitle } from "./gameChoice";
import { chosenModule, modules } from "./games";
import { shownName } from "./guest";
import { isWide, setDialogOpen, setText, setVisible } from "./dom";
import { currentScreen, state, statsIn } from "./state";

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
/** The chosen game, or "" for the list of games */
let kind = "";
/** Changes with every request and on closing, so that a late response is ignored. */
let request = 0;

/** Texts of one row, in the current language. */
export function describeGame(game: HistoryGame): Record<"outcome" | "details" | "change" | "rating", string> {
  const { rating_before: before, rating_after: after } = game;
  const opponent = game.opponent ? shownName(game.opponent) : t("unknownPlayer");
  const details = [new Date(game.finished_at).toLocaleString(getLocale(), { dateStyle: "medium", timeStyle: "short" })];
  const reasonKey = `history.reason.${game.finish_reason}`;
  if (hasMessage(reasonKey)) details.push(t(reasonKey));
  const rated = before !== undefined && after !== undefined;
  const diff = rated ? after - before : 0;
  return {
    outcome: `${t(`history.outcome.${game.outcome}`)} · ${opponent}`,
    details: details.join(" · "),
    change: rated ? `${diff > 0 ? "+" : diff < 0 ? "−" : ""}${Math.abs(diff)}` : "",
    rating: rated ? t("game.result.rating", { rating: after }) : t("history.unrated"),
  };
}

function fetchPage(before: string): Promise<HistoryPage> {
  const query = `kind=${encodeURIComponent(kind)}${before ? `&before=${encodeURIComponent(before)}` : ""}`;
  return getWithToken(`/api/games?${query}`);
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

/** Opens the list of games; on a wide window also the last chosen one. */
export function openHistory(): void {
  isOpen = true;
  forgetGame();
  fillHistory();
}

/** There is always a game next to the list, also after a phone has been turned on its side. */
export function fillHistory(): void {
  const dialog = document.getElementById("historySection") as HTMLDialogElement | null;
  if (dialog?.open === false) return; // it is being closed: "close" comes a moment later, and it must not open again
  if (isOpen && !kind && isWide()) openGameHistory(chosenModule().kind);
}

/** Opens the rating and the finished games of one kind of game. */
export function openGameHistory(chosen: string): void {
  forgetGame();
  kind = chosen;
  void load(false);
  if (!isWide()) document.getElementById("historyBackBtn")?.focus(); // the pressed button has disappeared
}

/** Back from a game to the list. */
export function showGameList(): void {
  const left = kind;
  forgetGame();
  document.querySelector<HTMLElement>(`#userStatsRows [data-kind="${left}"]`)?.focus();
}

/** Also forgets the loaded games: another player may sign in. */
export function closeHistory(): void {
  isOpen = false;
  forgetGame();
}

function forgetGame(): void {
  request++;
  kind = "";
  games = [];
  hasMore = false;
  status = "ready";
  renderHistory();
}

export function loadMoreHistory(): void {
  if (status !== "loading") void load(games.length > 0);
}

/** Adds a game that has just finished, if the finished games are open. */
export function refreshHistory(): void {
  if (isOpen && kind) void load(false);
}

function gameRow(game: HistoryGame): HTMLLIElement {
  const row = document.createElement("li");
  row.className = `history-row history-row--${game.outcome}`;
  const texts = describeGame(game);
  for (const part of ["outcome", "change", "details", "rating"] as const) {
    const cell = document.createElement("span");
    cell.className = `history-row__${part}`;
    cell.textContent = texts[part];
    row.append(cell);
  }
  return row;
}

/** Also called when the language or the ratings change. */
export function renderHistory(): void {
  setDialogOpen("historySection", isOpen);
  document.getElementById("historyBtn")?.setAttribute("aria-expanded", String(isOpen));
  const module = modules.find((m) => m.kind === kind);
  const empty = status === "ready" && games.length === 0;
  const columns = document.getElementById("historyColumns");
  columns?.classList.toggle("split--picked", !!kind);
  if (columns) columns.dataset.status = empty ? "empty" : games.length ? "ready" : status; // more games may be on their way
  const head = document.getElementById("historyHead");
  if (head) head.dataset.kind = kind;
  setText("historyName", module ? posterTitle(module) : "");
  const { rating, wins, losses } = statsIn(kind);
  setText("historyRating", kind ? String(rating) : "");
  setText("historyRecord", kind ? t("auth.statRecord", { wins, losses }) : "");
  setVisible("historyShare", wins + losses > 0);
  document.getElementById("historyShare")?.style?.setProperty("--share", String(wins / (wins + losses || 1)));
  document.querySelectorAll<HTMLElement>("#userStatsRows [data-kind]").forEach((band) => {
    band.setAttribute("aria-current", String(band.dataset.kind === kind));
  });
  document.getElementById("historyList")?.replaceChildren(...games.map(gameRow));

  const messages: Record<Status, string> = {
    loading: t("history.loading"),
    failed: t("history.failed"),
    ready: empty ? t("history.empty") : "",
  };
  setText("historyStatus", isOpen && kind ? messages[status] : "");
  setVisible("historySearchBtn", empty && currentScreen(state) === "lobby");
  const more = document.getElementById("historyMoreBtn");
  if (more) {
    more.classList.toggle("hidden", status !== "failed" && !hasMore);
    more.toggleAttribute("disabled", status === "loading");
    more.textContent = status === "failed" ? t("history.retry") : t("history.more");
  }
}

/** The player has no games of this kind yet: closes the list and opens the page of the game. */
export function openPlayedKind(): void {
  const chosen = kind;
  closeHistory();
  openGame(chosen);
}
