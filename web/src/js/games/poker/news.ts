import { formatNumber, t } from "../../../i18n/i18n";
import { cardLabel } from "../../gameUi/cardKeyboard";
import { playerName } from "../../gameUi/playerName";
import type { GameStateShape } from "../../state";
import { highestBet } from "./bets";
import { kickerPlace, shownName } from "./names";
import type { FinishedPokerHand } from "./state";

/** Who takes the pot after a showdown. */
export function resultTitle({ winner_id: winner, pot }: FinishedPokerHand, game: GameStateShape, playerId: string): string {
  if (!winner) return t("poker.divided", { chips: formatNumber(pot / 2) });
  const params = { name: playerName(game, winner), chips: formatNumber(pot) };
  return t(winner === playerId ? "poker.won" : "poker.lost", params);
}

/** The same after a fold, when nobody has seen the cards. */
export function foldText({ winner_id: winner, pot }: FinishedPokerHand, game: GameStateShape, playerId: string): string {
  const params = { name: playerName(game, winner), chips: formatNumber(pot) };
  return t(winner === playerId ? "poker.fold.won" : "poker.fold.lost", params);
}

function showdownNews(hand: FinishedPokerHand, game: GameStateShape, playerId: string): string[] {
  const kicker = kickerPlace(hand.hands);
  return [
    ...hand.hands.map((shown) => {
      const name = shown.player_id === playerId ? t("game.you") : playerName(game, shown.player_id);
      return `${name}: ${shownName(shown, kicker)}`;
    }),
    resultTitle(hand, game, playerId),
  ];
}

/** What the opponent has done, the new cards on the table, and the end of a hand. The player's own moves are not news to them. */
export function moveNews(before: GameStateShape, after: GameStateShape, playerId: string): string[] {
  const { poker: was } = before;
  const { poker: now } = after;
  if (after.gameId !== before.gameId && !after.finished) return [];
  if (was.number === 0) return [];
  const showdowns = now.showdowns.filter((hand) => !was.showdowns.includes(hand));
  if (showdowns.length > 0) return showdowns.flatMap((hand) => showdownNews(hand, after, playerId));
  if (now.folded && now.folded !== was.folded) return [foldText(now.folded, after, playerId)];
  if (after.finished || now.number !== was.number) return [];

  const news: string[] = [];
  const mover = before.currentPlayer;
  if (mover && mover !== playerId && after.currentPlayer && (after.currentPlayer !== mover || now.board.length > was.board.length)) {
    const name = playerName(after, mover);
    const paid = (was.stacks[mover] ?? 0) - (now.stacks[mover] ?? 0);
    const bet = (was.bets[mover] ?? 0) + paid;
    if (paid === 0) news.push(t("poker.news.check", { name }));
    else if (bet <= highestBet(was)) news.push(t("poker.news.call", { name, chips: formatNumber(paid) }));
    else news.push(t(now.stacks[mover] === 0 ? "poker.news.allIn" : highestBet(was) === 0 ? "poker.news.bet" : "poker.news.raise", { name, chips: formatNumber(bet) }));
  }
  const opened = now.board.slice(was.board.length);
  if (opened.length > 0) news.push(t("poker.news.board", { cards: opened.map((card) => cardLabel(card, null)).join(", ") }));
  return news;
}
