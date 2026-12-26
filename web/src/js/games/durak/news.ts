import { t } from "../../../i18n/i18n";
import { cardLabel } from "../../gameUi/cardKeyboard";
import { playerName } from "../../gameUi/playerName";
import type { GameStateShape } from "../../state";

type Table = Record<string, string | null | undefined>;

/** `key` is about "your opponent"; a watcher needs the name of the player instead. */
function newsText(key: string, game: GameStateShape, id: string | null, params: Record<string, string> = {}): string {
  if (!game.watching) return t(`news.${key}`, params);
  return t(`watch.news.${key}`, { ...params, name: playerName(game, id) });
}

const allBeaten = (table: Table) => Object.values(table).every(Boolean);

/** What the opponent has done, and the end of a round. The player's own moves are not news to them. */
export function moveNews(before: GameStateShape, after: GameStateShape, playerId: string): string[] {
  const name = (card: string) => cardLabel(card, after.durak.trumpSuit);
  if (after.gameId && after.gameId !== before.gameId) {
    return after.durak.trumpSuit ? [`${t("game.labelTrumpSuit")}: ${t(`card.suitName.${after.durak.trumpSuit}`)}`] : [];
  }
  const news: string[] = [];
  const old: Table = before.durak.tableCards;
  // The last defence may end the round at once: then it is only in the snapshot
  const isNewSnapshot = after.durak.beatenCardsSnapshot !== before.durak.beatenCardsSnapshot;
  const table: Table = (isNewSnapshot && after.durak.beatenCardsSnapshot) || after.durak.tableCards;

  if (before.durak.attackerId !== playerId) {
    const cards = Object.keys(table).filter((card) => !(card in old));
    if (cards.length > 0) news.push(newsText("attack", after, before.durak.attackerId, { cards: cards.map(name).join(", ") }));
  }
  if (before.durak.defenderId !== playerId) {
    for (const [attack, defence] of Object.entries(table)) {
      if (defence && !old[attack]) news.push(newsText("defend", after, before.durak.defenderId, { attack: name(attack), card: name(defence) }));
    }
  }
  const roundEnded = Object.keys(old).length > 0 && Object.keys(after.durak.tableCards).length === 0;
  if (roundEnded && !after.finished) {
    if (allBeaten(table === after.durak.tableCards ? old : table)) news.push(t("news.beaten"));
    else if (before.durak.defenderId !== playerId) news.push(newsText("pickUp", after, before.durak.defenderId));
  }
  return news;
}
