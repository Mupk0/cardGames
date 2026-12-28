import type { GameStateShape } from "../../state";
import { emptyTwentyOneState, type TwentyOneMessage, type TwentyOneState } from "./state";

/** The part of Twenty-one after a message. */
export function applyTwentyOneState(game: GameStateShape, data: TwentyOneMessage): TwentyOneState {
  const sameGame = !data.game_id || data.game_id === game.gameId;
  const before = sameGame ? game.twentyOne : emptyTwentyOneState();
  // After a reload nothing is known about the deal before, so its end is not news
  const dealEnded = before.deal > 0 && ((data.deal ?? 0) > before.deal || (!!data.finished && data.finish_reason === "deals"));
  const shownDeal = dealEnded ? (data.last_deal ?? null) : before.shownDeal;
  // A card that has ended the deal is shown in the hand first
  const cardsBefore = game.players.reduce((sum, p) => sum + (p.hand_size ?? 0), 0);
  const cardsAfter = shownDeal?.hands.reduce((sum, hand) => sum + hand.cards.length, 0) ?? 0;
  const interrupted = !!data.finished && data.finish_reason !== "deals";
  return {
    points: data.points ?? before.points,
    dealerId: data.dealer_id ?? before.dealerId,
    deal: data.deal ?? before.deal,
    won: data.won ?? before.won,
    stopped: data.stopped ?? before.stopped,
    dealsToWin: data.deals_to_win ?? before.dealsToWin,
    shownDeal: interrupted ? null : shownDeal,
    dealLaid: !interrupted && (dealEnded ? cardsAfter <= cardsBefore : before.dealLaid),
    moveSent: false,
  };
}
