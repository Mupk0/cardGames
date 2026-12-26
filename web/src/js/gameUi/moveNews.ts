// What has just happened in the game, in words: for screen readers and for reading aloud.

import { t } from "../../i18n/i18n";
import { announce, speak } from "../accessibility";
import type { GameStateShape } from "../state";
import { cardLabel } from "./cardKeyboard";
import { gameResult } from "./patchHud";

type Table = Record<string, string | null | undefined>;

const allBeaten = (table: Table) => Object.values(table).every(Boolean);

/** What the opponent has done, and the end of a round. The player's own moves are not news to them. */
export function moveNews(before: GameStateShape, after: GameStateShape, playerId: string): string[] {
  const name = (card: string) => cardLabel(card, after.trumpSuit);
  if (after.gameId && after.gameId !== before.gameId) {
    return after.trumpSuit ? [`${t("game.labelTrumpSuit")}: ${t(`card.suitName.${after.trumpSuit}`)}`] : [];
  }
  const news: string[] = [];
  const old: Table = before.tableCards;
  // The last defence may end the round at once: then it is only in the snapshot
  const isNewSnapshot = after.beatenCardsSnapshot !== before.beatenCardsSnapshot;
  const table: Table = (isNewSnapshot && after.beatenCardsSnapshot) || after.tableCards;

  if (before.attackerId !== playerId) {
    const cards = Object.keys(table).filter((card) => !(card in old));
    if (cards.length > 0) news.push(t("news.attack", { cards: cards.map(name).join(", ") }));
  }
  if (before.defenderId !== playerId) {
    for (const [attack, defence] of Object.entries(table)) {
      if (defence && !old[attack]) news.push(t("news.defend", { attack: name(attack), card: name(defence) }));
    }
  }
  const roundEnded = Object.keys(old).length > 0 && Object.keys(after.tableCards).length === 0;
  if (roundEnded && !after.finished) {
    if (allBeaten(table === after.tableCards ? old : table)) news.push(t("news.beaten"));
    else if (before.defenderId !== playerId) news.push(t("news.pickUp"));
  }
  return news;
}

const RESULTS = { draw: "game.statusDraw", lost: "game.statusYouLost", won: "game.statusYouWon" } as const;

/** Whose turn has come, or how the game has ended. Screen readers learn it from the page itself. */
export function turnNews(before: GameStateShape, after: GameStateShape, playerId: string): string[] {
  if (after.finished) return before.finished ? [] : [t(RESULTS[gameResult(after.winner, playerId)])];
  if (!after.currentPlayer || after.currentPlayer === before.currentPlayer) return [];
  return [t(after.currentPlayer === playerId ? "game.currentPlayerYou" : "news.opponentTurn")];
}

/** Call after every message about the game. */
export function reportNews(before: GameStateShape, after: GameStateShape, playerId: string): void {
  const moves = moveNews(before, after, playerId);
  announce(moves.join(". "));
  speak([...moves, ...turnNews(before, after, playerId)].join(". "));
}
