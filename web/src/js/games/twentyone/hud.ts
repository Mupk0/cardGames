import type { CardCode } from "../../../gameTypes";
import { setText } from "../../dom";
import { showMoveButton } from "../../gameUi/moveButton";
import { isComplete, pointsText } from "./points";

export interface TwentyOneHudSlice {
  /** For a watcher, instead of the points: who is to move */
  watchHint: string | null;
  hand: CardCode[];
  points: number;
  /** The player can take a card or stop */
  canMove: boolean;
  /** The hands of the last deal are on the table, and the next deal can be shown */
  canGoOn: boolean;
  deal: number;
  dealer: string;
}

/** The points of the hand, the information about the deal, and the buttons of the moves. */
export function patchTwentyOneHud({ watchHint, hand, points, canMove, canGoOn, deal, dealer }: TwentyOneHudSlice): void {
  setText("turnHint", watchHint ?? (hand.length > 0 ? pointsText(hand, points) : ""));
  setText("dealNumber", String(deal));
  setText("dealerName", dealer);
  showMoveButton("standBtn", canMove);
  showMoveButton("takeCardBtn", canMove && !isComplete(hand, points));
  showMoveButton("nextDealBtn", canGoOn);
}
