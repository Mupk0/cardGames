import { t } from "../../../i18n/i18n";
import { playerName } from "../../gameUi/playerName";
import type { GameStateShape } from "../../state";
import { pointsText } from "./points";
import type { DealHand, FinishedDeal } from "./state";

export function dealTitle(deal: FinishedDeal, game: GameStateShape, playerId: string): string {
  return deal.winner_id === playerId ? t("twentyOne.dealWon") : t("twentyOne.dealLost", { name: playerName(game, deal.winner_id) });
}

/** Whose hand it is, and what it is worth. */
export function describeHand(hand: DealHand, game: GameStateShape, playerId: string): { name: string; points: string } {
  const name = hand.player_id === playerId ? t("game.you") : playerName(game, hand.player_id);
  return { name, points: pointsText(hand.cards, hand.points) };
}

/** With equal points the dealer wins, which has to be explained. */
export function isTie(deal: FinishedDeal): boolean {
  return new Set(deal.hands.map((hand) => hand.points)).size === 1;
}

export function dealerText(game: GameStateShape, playerId: string): string {
  const { dealerId } = game.twentyOne;
  return dealerId === playerId ? t("twentyOne.youDeal") : t("twentyOne.deals", { name: playerName(game, dealerId) });
}

/** Who takes no more cards: the others may still take them. */
export function stoppedText(game: GameStateShape, playerId: string): string[] {
  return game.twentyOne.stopped.map((id) =>
    id === playerId ? t("twentyOne.youStopped") : t("twentyOne.watch.stand", { name: playerName(game, id) })
  );
}

/** What the opponent has done, and the end of a deal. The player's own moves are not news to them. */
export function moveNews(before: GameStateShape, after: GameStateShape, playerId: string): string[] {
  if (after.gameId && after.gameId !== before.gameId) return [dealerText(after, playerId)];
  const { shownDeal } = after.twentyOne;
  if (shownDeal && shownDeal !== before.twentyOne.shownDeal) {
    const result = [
      dealTitle(shownDeal, after, playerId),
      ...shownDeal.hands.map((hand) => {
        const { name, points } = describeHand(hand, after, playerId);
        return `${name}: ${points}`;
      }),
      ...(isTie(shownDeal) ? [t("twentyOne.tie")] : []),
    ];
    return after.finished ? result : [...result, dealerText(after, playerId)];
  }
  if (after.finished || after.twentyOne.deal !== before.twentyOne.deal) return [];
  const mover = before.players.find((p) => p.id === before.currentPlayer);
  if (!mover || mover.id === playerId) return [];
  const news = (key: string) => [
    after.watching ? t(`twentyOne.watch.${key}`, { name: playerName(after, mover.id) }) : t(`twentyOne.news.${key}`),
  ];
  const size = after.players.find((p) => p.id === mover.id)?.hand_size ?? 0;
  if (size > (mover.hand_size ?? size)) return news("take");
  return after.currentPlayer !== mover.id ? news("stand") : [];
}
