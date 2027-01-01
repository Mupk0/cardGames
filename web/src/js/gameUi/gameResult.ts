// The result of a finished game: stays on the screen until the player closes it or searches again.

import type { ServerTableState } from "../../gameTypes";
import { getLocale, t } from "../../i18n/i18n";
import { figure } from "../cardArt";
import { createSuitElement } from "../cards";
import { setText } from "../dom";
import { currentModule } from "../games";
import { drawPicture } from "../posterArt";
import { emptyGameState, setState, state, statsIn } from "../state";
import { log } from "../utils";
import { lastMoveMs } from "./cardMotion";
import { countUp, endSalute, salute } from "./effects";
import { gameResult } from "./patchHud";

interface GameResult {
  outcome: "draw" | "lost" | "won";
  /** The server's `finish_reason`; empty if it is unknown. */
  reason: string;
  loserName: string;
  opponentName: string;
  /** After the game; null for the bot */
  opponentRating: number | null;
  ratingBefore: number | null;
  ratingAfter: number | null;
  /** For a game of others: the name of the winner, and nothing about the rating */
  watchedWinner?: string;
  /** The game ended while the player had no connection */
  whileAway?: boolean;
}

const TITLES = { draw: "game.statusDraw", lost: "game.statusYouLost", won: "game.statusYouWon" } as const;

/** The reasons that all games have; the others are in the module of the game. */
const REASONS: Record<string, string> = {
  "won.give_up": "game.result.wonGiveUp",
  "won.missed_turns": "game.result.wonMissedTurns",
  "lost.give_up": "game.result.lostGiveUp",
  "lost.missed_turns": "game.result.lostMissedTurns",
  "draw.missed_turns": "game.result.drawMissedTurns",
};

/** Where the usual text says "your opponent" */
const WATCHED_REASONS: Record<string, string> = {
  "won.give_up": "watch.gaveUp",
  "won.missed_turns": "watch.missedTurns",
};

let shown: GameResult | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;

/** Describes the end of a game. `winner` in the message is the loser, empty for a draw. */
export function describeResult(
  data: Pick<ServerTableState, "winner" | "players" | "finish_reason">,
  playerId: string
): Pick<GameResult, "outcome" | "reason" | "loserName" | "opponentName" | "opponentRating"> {
  const loserId = data.winner || null;
  const players = data.players ?? [];
  const opponent = players.find((p) => p.id !== playerId);
  return {
    outcome: gameResult(loserId, playerId),
    reason: data.finish_reason ?? "",
    loserName: players.find((p) => p.id === loserId)?.username || t("unknownPlayer"),
    opponentName: opponent?.username || t("unknownPlayer"),
    opponentRating: opponent?.rating ?? null,
  };
}

/** The same from the side of the winner, who is not the player. */
export function describeWatched(data: Pick<ServerTableState, "winner" | "players" | "finish_reason">): GameResult {
  const winner = data.players?.find((p) => p.id !== data.winner);
  const result = describeResult(data, winner?.id ?? "");
  return { ...result, ratingBefore: null, ratingAfter: null, watchedWinner: winner?.username || t("unknownPlayer") };
}

function title({ outcome, reason, watchedWinner }: GameResult): string {
  if (watchedWinner !== undefined && outcome !== "draw") return t("watch.won", { name: watchedWinner });
  const { finishReasons, result } = currentModule();
  // Who has given up has not run out of chips
  return t(outcome === "lost" && Object.hasOwn(finishReasons, reason) ? result.lostTitle : TITLES[outcome]);
}

let drawn = "";

/** The picture of the game for this outcome; for a draw, two jacks who look at each other. */
function drawResult({ outcome }: GameResult): void {
  const box = document.getElementById("resultArt");
  const { kind, result, createCard } = currentModule();
  const key = [kind, outcome, getLocale()].join(); // the letters on the cards depend on the language
  if (!box || key === drawn) return;
  drawn = key;
  drawPicture(box, outcome === "draw" ? () => figure("J") + figure("J") : result[outcome], createCard);
  const poster = box.parentElement;
  for (const old of poster?.querySelectorAll(".game-result__suit") ?? []) old.remove();
  if (outcome === "won") poster?.append(...["H", "S", "C", "D"].map((suit) => createSuitElement("span", "game-result__suit", suit)));
}

export function resultReason({ outcome, reason, loserName, watchedWinner, whileAway }: Pick<GameResult, "outcome" | "reason" | "loserName" | "watchedWinner" | "whileAway">): string {
  const byRules = currentModule().finishReasons[reason];
  const key =
    (watchedWinner !== undefined ? byRules?.watched : undefined) ??
    byRules?.[outcome] ??
    (watchedWinner !== undefined ? WATCHED_REASONS[`${outcome}.${reason}`] : undefined) ??
    REASONS[`${outcome}.${reason}`];
  const text = key ? t(key, { name: loserName, winner: watchedWinner ?? "" }) : "";
  return whileAway ? `${t("game.result.whileAway")} ${text}`.trim() : text;
}

/** E.g. "Rating: 1524 (+24)"; empty until the new rating is known. */
export function ratingText(before: number | null, after: number | null): string {
  if (after === null) return "";
  if (before === null) return t("game.result.rating", { rating: after });
  return t("game.result.ratingChange", { rating: after, change: ratingChange(before, after) });
}

/** E.g. "+24" or "−24". */
function ratingChange(before: number, after: number): string {
  const diff = after - before;
  return diff > 0 ? `+${diff}` : diff < 0 ? `−${-diff}` : t("game.result.ratingSame");
}

export function showGameResult(data: ServerTableState): void {
  shown = state.gameState.watching
    ? describeWatched(data)
    : { ...describeResult(data, state.playerId), ratingBefore: state.ratings && statsIn(currentModule().kind).rating, ratingAfter: null, whileAway: data.ended_while_away };
  log(t("journal.gameFinished", { result: title(shown), reason: resultReason(shown) }));
  renderGameResult();
  clearTimeout(timer);
  const module = currentModule();
  const byRules = Object.hasOwn(module.finishReasons, shown.reason);
  const delay = shown.whileAway ? 0 : Math.max(lastMoveMs(byRules), byRules ? (module.lastLookMs?.() ?? 0) : 0);
  if (delay === 0) return openResult();
  document.getElementById("gameSection")?.classList.add("game-ending");
  timer = setTimeout(openResult, delay);
}

function openResult(): void {
  document.getElementById("gameResult")?.classList.remove("hidden");
  const section = document.getElementById("gameSection");
  section?.classList.remove("game-ending");
  section?.classList.add("game-over");
  if (shown?.outcome === "won" && shown.watchedWinner === undefined) {
    salute();
    countRating();
  }
  const title = document.getElementById("gameResultTitle");
  title?.focus({ preventScroll: true }); // read out by screen readers; the next Tab goes to the buttons
  title?.scrollIntoView({ block: "nearest" });
}

/** Once both the window is open and the new rating is known. */
function countRating(): void {
  const result = shown;
  if (!result || result.ratingBefore === null || result.ratingAfter === null) return;
  countUp("resultRating", result.ratingBefore, result.ratingAfter, () => shown === result);
}

/** Also called when the language changes. */
export function renderGameResult(): void {
  if (!shown) return;
  setText("gameResultTitle", title(shown));
  setText("gameResultReason", resultReason(shown));
  drawResult(shown);
  const { ratingBefore: before, ratingAfter: after } = shown;
  setText("resultRating", after === null ? "" : String(after));
  setText("resultChange", before === null || after === null ? "" : ratingChange(before, after));
  const { opponentRating, watchedWinner } = shown;
  setText("resultOpponentRating", opponentRating === null || watchedWinner !== undefined ? "" : t("game.result.opponentRating", { rating: opponentRating }));
  const panel = document.getElementById("gameResult");
  if (!panel) return;
  panel.dataset.outcome = shown.outcome;
  panel.classList.toggle("game-result--watched", watchedWinner !== undefined);
}

/** Call when the server has told the ratings, to show how the game has changed the one in this kind of game. */
export function noteRating(): void {
  const { rating } = statsIn(currentModule().kind);
  if (shown && shown.watchedWinner === undefined) {
    const isNew = shown.ratingAfter !== rating;
    shown.ratingAfter = rating;
    renderGameResult();
    const isOpen = document.getElementById("gameSection")?.classList.contains("game-over");
    if (isNew && isOpen && shown.outcome === "won") countRating();
  }
}

/** Removes the result together with the finished game. Does nothing if no result is shown. */
export function dismissGameResult(): void {
  if (!shown) return;
  shown = null;
  clearTimeout(timer);
  endSalute();
  document.getElementById("gameResult")?.classList.add("hidden");
  document.getElementById("gameSection")?.classList.remove("game-over", "game-ending");
  setState({ gameState: emptyGameState() });
}

export function forgetPlayer(): void {
  dismissGameResult();
  setState({ ratings: null });
}
