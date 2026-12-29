// What has just happened in the game, in words: for screen readers and for reading aloud.

import { t } from "../../i18n/i18n";
import { announce, speak } from "../accessibility";
import { currentModule } from "../games";
import type { GameStateShape } from "../state";
import { gameResult } from "./patchHud";
import { playerName } from "./playerName";

const RESULTS = { draw: "game.statusDraw", lost: "game.statusYouLost", won: "game.statusYouWon" } as const;

/** Whose turn has come, or how the game has ended. Screen readers learn it from the page itself. */
export function turnNews(before: GameStateShape, after: GameStateShape, playerId: string): string[] {
  if (after.finished && after.watching) {
    const winner = after.players.find((p) => p.id !== after.winner)?.id ?? null;
    return before.finished ? [] : [after.winner ? t("watch.won", { name: playerName(after, winner) }) : t(RESULTS.draw)];
  }
  if (after.finished) return before.finished ? [] : [t(RESULTS[gameResult(after.winner, playerId)])];
  if (!after.currentPlayer || after.currentPlayer === before.currentPlayer) return [];
  if (after.watching) return [t("game.turnOf", { name: playerName(after, after.currentPlayer) })];
  return [t(after.currentPlayer === playerId ? "game.currentPlayerYou" : "news.opponentTurn")];
}

/** Who has lost the connection or is back. */
export function connectionNews(before: GameStateShape, after: GameStateShape, playerId: string): string[] {
  if (after.finished) return []; // nobody is waited for any more
  return after.players.flatMap(({ id, offline }) => {
    const known = before.players.find((p) => p.id === id);
    if (id === playerId || !known || !!known.offline === !!offline) return [];
    return [t(offline ? "news.offline" : "news.online", { name: playerName(after, id) })];
  });
}

/** Call after every message about the game. */
export function reportNews(before: GameStateShape, after: GameStateShape, playerId: string): void {
  const moves = [...currentModule().news(before, after, playerId), ...connectionNews(before, after, playerId)];
  announce(moves.join(". "));
  speak([...moves, ...turnNews(before, after, playerId)].join(". "));
}
