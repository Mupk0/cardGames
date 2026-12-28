import type { GameStateShape } from "../../state";
import { emptyTwentyOneState, type TwentyOneMessage, type TwentyOneState } from "./state";

/** The part of Twenty-one after a message. */
export function applyTwentyOneState(game: GameStateShape, data: TwentyOneMessage): TwentyOneState {
  const sameGame = !data.game_id || data.game_id === game.gameId;
  const before = sameGame ? game.twentyOne : emptyTwentyOneState();
  // After a reload nothing is known about the deal before, so its end is not news
  const dealEnded = before.deal > 0 && ((data.deal ?? 0) > before.deal || (!!data.finished && data.finish_reason === "deals"));
  return {
    points: data.points ?? before.points,
    dealerId: data.dealer_id ?? before.dealerId,
    deal: data.deal ?? before.deal,
    won: data.won ?? before.won,
    dealsToWin: data.deals_to_win ?? before.dealsToWin,
    shownDeal: dealEnded ? (data.last_deal ?? null) : before.shownDeal,
    moveSent: false,
  };
}
