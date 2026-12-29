import { cardCount, t } from "../../../i18n/i18n";
import { playerName } from "../../gameUi/playerName";
import type { GameStateShape } from "../../state";
import { colorName, unoCardLabel } from "./card";
import { isBlack, parseUnoCard } from "./rules";

const sizeOf = ({ players }: GameStateShape, id: string) => players.find((p) => p.id === id)?.hand_size ?? 0;

/** Who has only one card left. */
export function lastCardTexts(game: GameStateShape, playerId: string): string[] {
  if (game.finished) return [];
  return game.players
    .filter((p) => p.hand_size === 1)
    .map((p) => (p.id === playerId ? t("uno.lastCard.mine") : t("uno.lastCard.other", { name: playerName(game, p.id) })));
}

/** What the opponent has done. The player's own moves are not news to them, but the last card of either is. */
export function moveNews(before: GameStateShape, after: GameStateShape, playerId: string): string[] {
  const moverId = before.currentPlayer;
  if (after.gameId !== before.gameId && !after.finished) return [];
  if (!moverId) return [];
  const news: string[] = [];
  const top = after.uno.pile[after.uno.pile.length - 1];
  const played = top !== undefined && top !== before.uno.pile[before.uno.pile.length - 1];
  const name = playerName(after, moverId);
  if (moverId !== playerId) {
    if (played) {
      news.push(t("uno.news.play", { name, card: unoCardLabel(top) }));
      if (isBlack(top)) news.push(t("uno.color", { color: colorName(after.uno.color) }));
      const other = after.players.find((p) => p.id !== moverId);
      if (other && !after.finished && "SRDF".includes(parseUnoCard(top).value)) {
        const cards = sizeOf(after, other.id) - sizeOf(before, other.id);
        const who = other.id === playerId ? "mine" : "other";
        const params = { name: playerName(after, other.id), cards: cardCount(cards) };
        news.push(t(cards > 0 ? `uno.news.takes.${who}` : `uno.news.skips.${who}`, params));
      }
    } else if (sizeOf(after, moverId) > sizeOf(before, moverId)) {
      news.push(t("uno.news.draw", { name }));
    }
  }
  const known = lastCardTexts(before, playerId);
  return [...news, ...lastCardTexts(after, playerId).filter((text) => !known.includes(text))];
}
